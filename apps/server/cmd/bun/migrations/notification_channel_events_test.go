package migrations

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

func TestNotificationChannelEventsMigration(t *testing.T) {
	forEachBackend(t, func(t *testing.T, db *bun.DB) {
		ctx := context.Background()
		before := migrate.NewMigrations()
		for _, m := range Migrations.Sorted() {
			if m.Name < "20261227120000" {
				before.Add(m)
			}
		}
		_, err := migrate.NewMigrator(db, before).Migrate(ctx)
		require.NoError(t, err)

		workspaceID, id := uuid.NewString(), uuid.NewString()
		_, err = db.ExecContext(ctx, "INSERT INTO workspaces (id, name) VALUES (?, 'Old')", workspaceID)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "INSERT INTO notification_channels (id, workspace_id, name, type, active, config) VALUES (?, ?, 'Ops', 'webhook', TRUE, '{}')", id, workspaceID)
		require.NoError(t, err)

		migrator := migrate.NewMigrator(db, Migrations)
		upgrade := func() {
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)
			var count int
			require.NoError(t, db.NewRaw("SELECT COUNT(*) FROM notification_channels WHERE id = ? AND active AND events IS NULL", id).Scan(ctx, &count))
			require.Equal(t, 1, count, "the existing channel still gets all events")
		}
		upgrade()
		_, err = db.ExecContext(ctx, `UPDATE notification_channels SET events = '["down"]' WHERE id = ?`, id)
		require.NoError(t, err)
		_, err = migrator.Rollback(ctx)
		require.NoError(t, err)
		// Rolling back discards the selection and keeps the channel.
		upgrade()
	})
}
