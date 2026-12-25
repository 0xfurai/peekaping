package modules_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/modules/monitor_group"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/modules/workspace/workspacetest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/driver/pgdriver"
	"github.com/uptrace/bun/driver/sqliteshim"
	"github.com/uptrace/bun/migrate"
)

func onEveryGroupBackend(t *testing.T, exercise func(t *testing.T, db *bun.DB)) {
	t.Helper()
	migrated := func(t *testing.T, db *bun.DB) {
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		migrator := migrate.NewMigrator(db, migrations.Migrations)
		require.NoError(t, migrator.Init(context.Background()))
		_, err := migrator.Migrate(context.Background())
		require.NoError(t, err)
		exercise(t, db)
	}
	t.Run("SQLite", func(t *testing.T) {
		sqlDB, err := sql.Open(sqliteshim.ShimName, filepath.Join(t.TempDir(), "monitor-groups.db"))
		require.NoError(t, err)
		sqlDB.SetMaxOpenConns(1)
		migrated(t, bun.NewDB(sqlDB, sqlitedialect.New()))
	})
	t.Run("Postgres", func(t *testing.T) {
		dsn := os.Getenv("PEE_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("set PEE_TEST_POSTGRES_DSN to run PostgreSQL integration checks")
		}
		admin := bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
		schema := "pp40_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		_, err := admin.Exec("CREATE SCHEMA ?", bun.Ident(schema))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := admin.Exec("DROP SCHEMA ? CASCADE", bun.Ident(schema))
			require.NoError(t, err)
			require.NoError(t, admin.Close())
		})
		connector := pgdriver.NewConnector(pgdriver.WithDSN(dsn), pgdriver.WithConnParams(map[string]any{"search_path": schema}))
		migrated(t, bun.NewDB(sql.OpenDB(connector), pgdialect.New()))
	})
}

// PP-40: a group belongs to its workspace, for every read and write
func TestMonitorGroupRepositoryStaysInItsWorkspace(t *testing.T) {
	onEveryGroupBackend(t, func(t *testing.T, db *bun.DB) {
		ctx := context.Background()
		mine := workspace.ID(workspacetest.OldestOrAdd(t, db))
		other := workspacetest.Other
		workspacetest.Add(t, db, other, "Other")
		repo := monitor_group.NewSQLRepository(db)

		top, err := repo.Create(ctx, mine, &monitor_group.Model{Name: "Top", WorkspaceID: other})
		require.NoError(t, err)
		inner, err := repo.Create(ctx, mine, &monitor_group.Model{Name: "Inner", ParentID: top.ID})
		require.NoError(t, err)

		found, err := repo.FindByID(ctx, mine, inner.ID)
		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, mine, found.WorkspaceID, "the argument's workspace, whatever the group says")
		assert.Equal(t, top.ID, found.ParentID)
		for _, id := range []string{inner.ID, "nope"} {
			found, err = repo.FindByID(ctx, other, id)
			require.NoError(t, err)
			assert.Nil(t, found)
		}
		all, err := repo.FindAll(ctx, other)
		require.NoError(t, err)
		assert.Empty(t, all)
		assert.ErrorIs(t, repo.Update(ctx, other, &monitor_group.Model{ID: inner.ID, Name: "Hijacked"}), monitor_group.ErrNotFound)
		assert.ErrorIs(t, repo.Delete(ctx, other, top.ID), monitor_group.ErrNotFound)

		all, err = repo.FindAll(ctx, mine)
		require.NoError(t, err)
		require.Len(t, all, 2)
		assert.ElementsMatch(t, []string{"Top", "Inner"}, []string{all[0].Name, all[1].Name})
	})
}
