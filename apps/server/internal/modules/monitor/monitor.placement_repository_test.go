package monitor

import (
	"context"
	"testing"

	"peekaping/internal/modules/shared"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

// PP-40: a monitor's group and position

func insertGroup(t *testing.T, db *bun.DB, workspaceID, name string) string {
	t.Helper()
	id := uuid.NewString()
	_, err := db.Exec("INSERT INTO monitor_groups (id, workspace_id, name) VALUES (?, ?, ?)", id, workspaceID, name)
	require.NoError(t, err)
	return id
}

func TestSQLRepository_GroupAndPositionAreWrittenByPlaceAlone(t *testing.T) {
	forEachSQLBackend(t, func(t *testing.T, db *bun.DB) {
		repo := NewSQLRepository(db)
		ctx := context.Background()
		group := insertGroup(t, db, string(testWorkspace), "Prod")
		created, err := repo.Create(ctx, testWorkspace, monitorOn("Api", true, "local"))
		require.NoError(t, err)

		require.NoError(t, repo.Place(ctx, testWorkspace, shared.Placed{ID: created.ID, Container: group, Position: 3}))

		placed, err := repo.FindByID(ctx, testWorkspace, created.ID)
		require.NoError(t, err)
		assert.Equal(t, group, placed.GroupID)
		assert.Equal(t, 3, placed.Position)
		assert.True(t, placed.UpdatedAt.Equal(created.UpdatedAt), "a move is not a save: the stale watchdog reads updated_at")

		// A full update and a partial update carry no group or position
		full := monitorOn("Renamed", true, "local")
		require.NoError(t, repo.UpdateFull(ctx, testWorkspace, created.ID, full, nil))
		name := "Again"
		require.NoError(t, repo.UpdatePartial(ctx, testWorkspace, created.ID, &UpdateModel{Name: &name}))
		kept, err := repo.FindByID(ctx, testWorkspace, created.ID)
		require.NoError(t, err)
		assert.Equal(t, group, kept.GroupID)
		assert.Equal(t, 3, kept.Position)

		assert.ErrorIs(t, repo.Place(ctx, otherWorkspace, shared.Placed{ID: created.ID}), ErrMonitorNotFound)
		found, err := repo.GroupInWorkspace(ctx, testWorkspace, group)
		require.NoError(t, err)
		assert.True(t, found)
		found, err = repo.GroupInWorkspace(ctx, otherWorkspace, group)
		require.NoError(t, err)
		assert.False(t, found)
		places, err := repo.FindPlaced(ctx, otherWorkspace, group)
		require.NoError(t, err)
		assert.Empty(t, places)
		listed, err := repo.FindAllInGroup(ctx, otherWorkspace, group, 0, 10, "", nil, nil, nil, "")
		require.NoError(t, err)
		assert.Empty(t, listed)
	})
}

// The monitors of a group come by position, and those nobody placed first, newest first
func TestSQLRepository_AGroupIsListedByPositionThenNewestFirst(t *testing.T) {
	forEachSQLBackend(t, func(t *testing.T, db *bun.DB) {
		repo := NewSQLRepository(db)
		ctx := context.Background()
		group := insertGroup(t, db, string(testWorkspace), "Prod")
		ids := map[string]string{}
		for name, position := range map[string]int{"Second": 2, "First": 1} {
			m, err := repo.Create(ctx, testWorkspace, monitorOn(name, true, "local"))
			require.NoError(t, err)
			require.NoError(t, repo.Place(ctx, testWorkspace, shared.Placed{ID: m.ID, Container: group, Position: position}))
			ids[name] = m.ID
		}
		for _, name := range []string{"Older", "Newer"} {
			m, err := repo.Create(ctx, testWorkspace, monitorOn(name, true, "local"))
			require.NoError(t, err)
			require.NoError(t, repo.Place(ctx, testWorkspace, shared.Placed{ID: m.ID, Container: group}))
			ids[name] = m.ID
		}

		listed, err := repo.FindAllInGroup(ctx, testWorkspace, group, 0, 10, "", nil, nil, nil, "")
		require.NoError(t, err)
		places, err := repo.FindPlaced(ctx, testWorkspace, group)
		require.NoError(t, err)

		want := []string{ids["Newer"], ids["Older"], ids["First"], ids["Second"]}
		assert.Equal(t, want, idsOf(listed))
		var placed []string
		for _, p := range places {
			placed = append(placed, p.ID)
		}
		assert.Equal(t, want, placed)
	})
}
