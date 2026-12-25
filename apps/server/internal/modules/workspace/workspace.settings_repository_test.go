package workspace_test

import (
	"context"
	"testing"
	"time"

	"peekaping/internal/dbtx"
	"peekaping/internal/modules/setting"
	"peekaping/internal/modules/workspace"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

func TestWorkspaceSettings_EachWorkspaceReadsAndWritesItsOwn(t *testing.T) {
	forEachBackend(t, func(t *testing.T, db *bun.DB, repo workspace.Repository) {
		ctx := context.Background()
		first, err := repo.Create(ctx, "First")
		require.NoError(t, err)
		second, err := repo.Create(ctx, "Second")
		require.NoError(t, err)
		settings := setting.NewSQLWorkspaceRepository(db)

		got, err := settings.GetByKey(ctx, first.ID, setting.DataRetentionPeriodKey)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "180", got.Value, "a new workspace starts with the default")

		set, err := settings.SetByKey(ctx, first.ID, setting.DataRetentionPeriodKey, &setting.Model{Value: "1", Type: "int"})
		require.NoError(t, err)
		assert.Equal(t, setting.Model{Key: setting.DataRetentionPeriodKey, Value: "1", Type: "int", CreatedAt: set.CreatedAt, UpdatedAt: set.UpdatedAt}, *set)
		_, err = settings.SetByKey(ctx, first.ID, setting.DataRetentionPeriodKey, &setting.Model{Value: "2", Type: "int"})
		require.NoError(t, err)

		mine, err := settings.GetByKey(ctx, first.ID, setting.DataRetentionPeriodKey)
		require.NoError(t, err)
		assert.Equal(t, "2", mine.Value, "a second write replaces the first")
		theirs, err := settings.GetByKey(ctx, second.ID, setting.DataRetentionPeriodKey)
		require.NoError(t, err)
		assert.Equal(t, "180", theirs.Value, "and the other workspace keeps its own")

		require.NoError(t, settings.DeleteByKey(ctx, first.ID, setting.DataRetentionPeriodKey))
		gone, err := settings.GetByKey(ctx, first.ID, setting.DataRetentionPeriodKey)
		require.NoError(t, err)
		assert.Nil(t, gone)
		kept, err := settings.GetByKey(ctx, second.ID, setting.DataRetentionPeriodKey)
		require.NoError(t, err)
		assert.NotNil(t, kept, "a delete reaches one workspace")

		_, err = settings.SetByKey(ctx, first.ID, setting.DataRetentionPeriodKey, &setting.Model{Value: "7", Type: "int"})
		require.NoError(t, err)
		again, err := settings.GetByKey(ctx, first.ID, setting.DataRetentionPeriodKey)
		require.NoError(t, err)
		assert.Equal(t, "7", again.Value, "and a key that was deleted can be set again")
	})
}

func TestWorkspaceSettings_ReplaceReturnsWhatItReplaced(t *testing.T) {
	forEachBackend(t, func(t *testing.T, db *bun.DB, repo workspace.Repository) {
		ctx := context.Background()
		created, err := repo.Create(ctx, "Acme")
		require.NoError(t, err)
		settings := setting.NewSQLWorkspaceRepository(db)

		before, err := settings.ReplaceByKey(ctx, created.ID, "key", &setting.Model{Value: "1", Type: "int"})
		require.NoError(t, err)
		assert.Nil(t, before, "nothing was stored under the key")
		before, err = settings.ReplaceByKey(ctx, created.ID, "key", &setting.Model{Value: "2", Type: "string"})
		require.NoError(t, err)
		require.NotNil(t, before)
		assert.Equal(t, "1", before.Value)

		stored, err := settings.GetByKey(ctx, created.ID, "key")
		require.NoError(t, err)
		assert.Equal(t, "2", stored.Value)
		assert.Equal(t, "string", stored.Type)
	})
}

// A write under way when the replacement comes is in what the replacement returns, whether the key
// had a row before or not
func TestWorkspaceSettings_ReplaceWaitsForAnotherWriter(t *testing.T) {
	for name, had := range map[string]bool{"the key has a value": true, "the key has none": false} {
		t.Run(name, func(t *testing.T) {
			forEachBackend(t, func(t *testing.T, db *bun.DB, repo workspace.Repository) {
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				created, err := repo.Create(ctx, "Acme")
				require.NoError(t, err)
				settings := setting.NewSQLWorkspaceRepository(db)
				if had {
					_, err = settings.SetByKey(ctx, created.ID, "key", &setting.Model{Value: "180", Type: "int"})
					require.NoError(t, err)
				}
				type result struct {
					before *setting.Model
					err    error
				}
				replaced := make(chan result, 1)
				transactor := dbtx.NewSQLTransactor(db)

				err = transactor.WithTx(ctx, func(txCtx context.Context) error {
					_, err := settings.SetByKey(txCtx, created.ID, "key", &setting.Model{Value: "365", Type: "int"})
					go func() {
						var r result
						r.err = transactor.WithTx(ctx, func(ctx context.Context) error {
							var err error
							r.before, err = settings.ReplaceByKey(ctx, created.ID, "key", &setting.Model{Value: "180", Type: "int"})
							return err
						})
						replaced <- r
					}()
					select {
					case <-replaced:
						t.Error("the replacement did not wait for the write")
					case <-time.After(200 * time.Millisecond):
					}
					return err
				})
				require.NoError(t, err)

				r := <-replaced
				require.NoError(t, r.err)
				require.NotNil(t, r.before)
				assert.Equal(t, "365", r.before.Value)
			})
		})
	}
}
