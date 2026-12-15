package notification_sent_history_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"peekaping/internal/modules/workspace/workspacetest"
	"strings"
	"testing"
	"time"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/config"
	"peekaping/internal/infra"
	"peekaping/internal/modules/notification_sent_history"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
	"github.com/uptrace/bun/migrate"
	"go.uber.org/zap"
)

const certificate = "certificate"

// sqliteDB opens a SQLite database the way the app does.
func sqliteDB(t *testing.T) *bun.DB {
	t.Helper()
	db, err := infra.ProvideSQLDB(&config.Config{DBType: "sqlite", DBName: filepath.Join(t.TempDir(), "history.db")}, zap.NewNop().Sugar())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

// postgresDB opens an empty schema in the database at PEE_TEST_POSTGRES_DSN.
func postgresDB(t *testing.T) *bun.DB {
	t.Helper()
	dsn := os.Getenv("PEE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set PEE_TEST_POSTGRES_DSN to run the PostgreSQL tests")
	}
	admin := bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
	schema := "history_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := admin.Exec("CREATE SCHEMA ?", bun.Ident(schema))
	require.NoError(t, err)
	connector := pgdriver.NewConnector(pgdriver.WithDSN(dsn), pgdriver.WithConnParams(map[string]any{"search_path": schema}))
	db := bun.NewDB(sql.OpenDB(connector), pgdialect.New())
	// assert, not require, so a failed close still drops the schema.
	t.Cleanup(func() {
		assert.NoError(t, db.Close())
		_, err := admin.Exec("DROP SCHEMA ? CASCADE", bun.Ident(schema))
		assert.NoError(t, err)
		assert.NoError(t, admin.Close())
	})
	return db
}

// forEachBackend runs fn against a sent-history service on every database backend. newMonitor
// makes a monitor in the database and returns its id: history belongs to a monitor.
func forEachBackend(t *testing.T, fn func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string)) {
	forEachBackendDB(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string, _ *bun.DB) {
		fn(t, svc, newMonitor)
	})
}

// forEachBackendDB is forEachBackend for a test that also reaches the database itself, to backdate
// or delete rows.
func forEachBackendDB(t *testing.T, fn func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string, db *bun.DB)) {
	sqlBackend := func(open func(*testing.T) *bun.DB) func(*testing.T) {
		return func(t *testing.T) {
			db := open(t)
			ctx := context.Background()
			migrator := migrate.NewMigrator(db, migrations.Migrations)
			require.NoError(t, migrator.Init(ctx))
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)
			newMonitor := func() string {
				id := uuid.NewString()
				workspacetest.OldestOrAdd(t, db)
				_, err := db.Exec(`INSERT INTO monitors (id, workspace_id, type, name, interval, timeout, max_retries, retry_interval, resend_interval) VALUES (?, (SELECT id FROM workspaces ORDER BY created_at, id LIMIT 1), 'http', 'Monitor', 60, 10, 1, 10, 0)`, id)
				require.NoError(t, err)
				return id
			}
			fn(t, notification_sent_history.NewService(notification_sent_history.NewSQLRepository(db), zap.NewNop().Sugar()), newMonitor, db)
		}
	}
	t.Run("SQLite", sqlBackend(sqliteDB))
	t.Run("Postgres", sqlBackend(postgresDB))
}

func record(t *testing.T, svc notification_sent_history.Service, notificationType, monitorID string, days int) {
	t.Helper()
	require.NoError(t, svc.RecordNotificationSent(context.Background(), notificationType, monitorID, days))
}

func sent(t *testing.T, svc notification_sent_history.Service, notificationType, monitorID string, days int) bool {
	t.Helper()
	ok, err := svc.CheckIfNotificationSent(context.Background(), notificationType, monitorID, days)
	require.NoError(t, err)
	return ok
}

// history returns the days recorded for monitorID and notificationType.
func history(t *testing.T, svc notification_sent_history.Service, monitorID, notificationType string) []int {
	t.Helper()
	models, err := svc.GetNotificationHistory(context.Background(), monitorID, notificationType)
	require.NoError(t, err)
	days := []int{}
	for _, m := range models {
		days = append(days, m.Days)
	}
	return days
}

func TestRecordNotificationSent_IsIdempotent(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string) {
		monitorID := newMonitor()

		record(t, svc, certificate, monitorID, 7)
		record(t, svc, certificate, monitorID, 7)

		assert.Equal(t, []int{7}, history(t, svc, monitorID, certificate))
	})
}

func TestCheckIfNotificationSent_ThresholdOrANearerOne(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string) {
		monitorID, otherMonitorID := newMonitor(), newMonitor()

		record(t, svc, certificate, monitorID, 21)
		assert.True(t, sent(t, svc, certificate, monitorID, 21))
		assert.False(t, sent(t, svc, certificate, monitorID, 14), "14 is still due after 21")
		assert.False(t, sent(t, svc, certificate, monitorID, 7), "7 is still due after 21")
		assert.False(t, sent(t, svc, certificate, otherMonitorID, 21), "another monitor has its own history")
		assert.False(t, sent(t, svc, "monitor", monitorID, 21), "another type has its own history")

		record(t, svc, certificate, monitorID, 7)
		assert.True(t, sent(t, svc, certificate, monitorID, 14), "7 covers the farther 14")
		assert.True(t, sent(t, svc, certificate, monitorID, 7))
	})
}

func TestClearNotificationHistory_ClearsOnlyThatMonitorAndType(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string) {
		monitorID, otherMonitorID := newMonitor(), newMonitor()
		record(t, svc, certificate, monitorID, 7)
		record(t, svc, certificate, monitorID, 14)
		record(t, svc, certificate, otherMonitorID, 7)
		record(t, svc, "monitor", monitorID, 7)

		require.NoError(t, svc.ClearNotificationHistory(context.Background(), monitorID, certificate))

		assert.Empty(t, history(t, svc, monitorID, certificate))
		assert.Equal(t, []int{7}, history(t, svc, otherMonitorID, certificate))
		assert.Equal(t, []int{7}, history(t, svc, monitorID, "monitor"))
	})
}

func TestCleanupOldRecords_KeepsRecentRows(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string) {
		monitorID := newMonitor()
		record(t, svc, certificate, monitorID, 7)

		require.NoError(t, svc.CleanupOldRecords(context.Background(), 90))

		assert.Equal(t, []int{7}, history(t, svc, monitorID, certificate))
	})
}

// A cutoff a day in the future makes every row old, which tests the delete
// without backdating rows.
func TestCleanupOldRecords_RemovesRowsCreatedBeforeTheCutoff(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string) {
		monitorID := newMonitor()
		record(t, svc, "monitor", monitorID, 7)

		require.NoError(t, svc.CleanupOldRecords(context.Background(), -1))

		assert.Empty(t, history(t, svc, monitorID, "monitor"))
	})
}

// backdate makes the monitor's records of the type days old.
func backdate(t *testing.T, db *bun.DB, monitorID, notificationType string, days int) {
	t.Helper()
	_, err := db.Exec("UPDATE notification_sent_history SET created_at = ? WHERE monitor_id = ? AND type = ?", time.Now().AddDate(0, 0, -days), monitorID, notificationType)
	require.NoError(t, err)
}

// A certificate record is what keeps an expiry notification from being sent again while the
// certificate stays inside its threshold, which can be farther out than the retention (PP-253). It
// goes when the certificate changes or the monitor is deleted, not by age.
func TestCleanupOldRecords_KeepsCertificateRecordsWhateverTheirAge(t *testing.T) {
	forEachBackendDB(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string, db *bun.DB) {
		monitorID := newMonitor()
		record(t, svc, certificate, monitorID, 120)
		record(t, svc, "monitor", monitorID, 7)
		backdate(t, db, monitorID, certificate, 100)
		backdate(t, db, monitorID, "monitor", 100)

		require.NoError(t, svc.CleanupOldRecords(context.Background(), 90))

		assert.Equal(t, []int{120}, history(t, svc, monitorID, certificate), "the 100 day old certificate record stays")
		assert.Empty(t, history(t, svc, monitorID, "monitor"), "another type goes by the retention")
	})
}

// The records belong to the monitor: deleting it removes them, so no age-based delete is needed
// for them.
func TestDeletingAMonitor_RemovesItsRecords(t *testing.T) {
	forEachBackendDB(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string, db *bun.DB) {
		monitorID, otherMonitorID := newMonitor(), newMonitor()
		record(t, svc, certificate, monitorID, 7)
		record(t, svc, "monitor", monitorID, 7)
		record(t, svc, certificate, otherMonitorID, 7)

		_, err := db.Exec("DELETE FROM monitors WHERE id = ?", monitorID)
		require.NoError(t, err)

		assert.Empty(t, history(t, svc, monitorID, certificate))
		assert.Empty(t, history(t, svc, monitorID, "monitor"))
		assert.Equal(t, []int{7}, history(t, svc, otherMonitorID, certificate), "another monitor's records stay")
	})
}

// A monitor can be deleted while a check of it is still being handled. The record for it has
// nothing to belong to then, and is dropped without a failure.
func TestRecordNotificationSent_ForADeletedMonitorIsSkipped(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc notification_sent_history.Service, newMonitor func() string) {
		deleted := uuid.NewString()

		require.NoError(t, svc.RecordNotificationSent(context.Background(), certificate, deleted, 7))

		assert.Empty(t, history(t, svc, deleted, certificate))
	})
}
