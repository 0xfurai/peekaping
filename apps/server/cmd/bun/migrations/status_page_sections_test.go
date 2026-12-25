package migrations

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

// The upgrade to status page sections (PP-40) leaves every link of a page in no section at position
// 0, and can be rolled back and run again with the links kept
func TestStatusPageSectionsMigration(t *testing.T) {
	forEachBackend(t, func(t *testing.T, db *bun.DB) {
		ctx := context.Background()
		before := migrate.NewMigrations()
		for _, m := range Migrations.Sorted() {
			if m.Name < "20261225150000" {
				before.Add(m)
			}
		}
		_, err := migrate.NewMigrator(db, before).Migrate(ctx)
		require.NoError(t, err)

		page, monitor := uuid.NewString(), uuid.NewString()
		workspaceID := uuid.NewString()
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{"INSERT INTO workspaces (id, name) VALUES (?, 'Old')", []any{workspaceID}},
			{"INSERT INTO status_pages (id, workspace_id, slug, title) VALUES (?, ?, 'old', 'Old')", []any{page, workspaceID}},
			{"INSERT INTO monitors (id, workspace_id, type, name, interval, timeout, max_retries, retry_interval, resend_interval) VALUES (?, ?, 'http', 'Monitor', 60, 10, 1, 10, 0)", []any{monitor, workspaceID}},
			{"INSERT INTO monitor_status_pages (id, monitor_id, status_page_id) VALUES (?, ?, ?)", []any{uuid.NewString(), monitor, page}},
		} {
			_, err := db.ExecContext(ctx, statement.query, statement.args...)
			require.NoError(t, err)
		}

		migrator := migrate.NewMigrator(db, Migrations)
		upgrade := func() {
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)
			var unplaced int
			require.NoError(t, db.NewRaw("SELECT COUNT(*) FROM monitor_status_pages WHERE monitor_id = ? AND section_id IS NULL AND position = 0", monitor).Scan(ctx, &unplaced))
			assert.Equal(t, 1, unplaced)
		}
		upgrade()
		_, err = migrator.Rollback(ctx)
		require.NoError(t, err)
		var links int
		require.NoError(t, db.NewRaw("SELECT COUNT(*) FROM monitor_status_pages").Scan(ctx, &links))
		assert.Equal(t, 1, links, "a rollback keeps the links")
		upgrade()
	})
}
