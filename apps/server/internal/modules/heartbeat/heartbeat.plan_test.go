package heartbeat_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/modules/workspace/workspacetest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/migrate"
)

// queryRecorder keeps the statements a bun.DB runs on heartbeats
type queryRecorder struct{ queries *[]string }

func (r queryRecorder) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context {
	return ctx
}

func (r queryRecorder) AfterQuery(_ context.Context, event *bun.QueryEvent) {
	if strings.Contains(event.Query, `"heartbeats"`) && !strings.HasPrefix(event.Query, "EXPLAIN") {
		*r.queries = append(*r.queries, event.Query)
	}
}

// planOf is the plan the database picks for the query
func planOf(t *testing.T, db *bun.DB, query string) string {
	t.Helper()
	explain := "EXPLAIN QUERY PLAN "
	if db.Dialect().Name() == dialect.PG {
		explain = "EXPLAIN "
	}
	rows, err := db.QueryContext(context.Background(), explain+query)
	require.NoError(t, err)
	defer rows.Close()
	columns, err := rows.Columns()
	require.NoError(t, err)
	var plan []string
	for rows.Next() {
		var detail string
		into := make([]any, len(columns))
		for i := range into {
			into[i] = new(any)
		}
		// The plan's text is the last column on SQLite and the only one on PostgreSQL
		into[len(into)-1] = &detail
		require.NoError(t, rows.Scan(into...))
		plan = append(plan, detail)
	}
	require.NoError(t, rows.Err())
	return strings.Join(plan, "\n")
}

// Every heartbeat writes to each index, so there are few of them, and each query has to find its
// rows, in order, through one of those.
func TestSQLRepository_EachQueryReadsThroughAnIndex(t *testing.T) {
	important := true
	for _, backend := range []struct {
		name string
		open func(*testing.T) *bun.DB
	}{{"SQLite", sqliteDB}, {"Postgres", postgresDB}} {
		t.Run(backend.name, func(t *testing.T) {
			ctx := context.Background()
			db := backend.open(t)
			migrator := migrate.NewMigrator(db, migrations.Migrations)
			require.NoError(t, migrator.Init(ctx))
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)
			workspaceID := workspace.ID(workspacetest.OldestOrAdd(t, db))
			monitorID := uuid.NewString()
			workspacetest.InsertMonitor(t, db, monitorID)
			if db.Dialect().Name() == dialect.PG {
				// PostgreSQL reads a small table whole, and sorts it, whatever indexes it has. The
				// settings are the connection's, so there is one.
				db.SetMaxOpenConns(1)
				for _, setting := range []string{"enable_seqscan", "enable_sort", "enable_bitmapscan"} {
					_, err := db.Exec("SET ? = off", bun.Ident(setting))
					require.NoError(t, err)
				}
			}
			var queries []string
			db.AddQueryHook(queryRecorder{&queries})
			repo := heartbeat.NewSQLRepository(db)
			now := time.Now().UTC()

			for _, tc := range []struct {
				name  string
				index string // empty for the primary key's, whose name is the database's
				run   func() error
			}{
				{"the list", "idx_heartbeats_monitor_time_important", func() error {
					_, err := repo.FindByMonitorIDPaginated(ctx, monitorID, "", 50, 0, nil, true)
					return err
				}},
				{"the list of one probe", "idx_heartbeats_monitor_probe_time", func() error {
					_, err := repo.FindByMonitorIDPaginated(ctx, monitorID, shared.LocalProbeID, 1, 0, nil, false)
					return err
				}},
				{"the important list", "idx_heartbeats_monitor_important_time", func() error {
					_, err := repo.FindByMonitorIDPaginated(ctx, monitorID, "", 10, 0, &important, false)
					return err
				}},
				{"the export", "idx_heartbeats_monitor_time_important", func() error {
					_, err := repo.FindExportPage(ctx, workspaceID, monitorID, &heartbeat.ExportCursor{Time: now, ID: uuid.NewString()}, 100)
					return err
				}},
				{"the uptime", "idx_heartbeats_monitor_", func() error {
					_, err := repo.FindUptimeStatsByMonitorID(ctx, monitorID, map[string]time.Duration{"24h": 24 * time.Hour}, now)
					return err
				}},
				{"the cleanup", "idx_heartbeats_monitor_time_important", func() error {
					_, err := repo.DeleteOlderThan(ctx, workspaceID, now)
					return err
				}},
				{"a monitor's deletion", "idx_heartbeats_monitor_", func() error { return repo.DeleteByMonitorID(ctx, monitorID) }},
				{"one heartbeat", "", func() error {
					_, err := repo.FindByID(ctx, uuid.NewString())
					return err
				}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					queries = nil
					require.NoError(t, tc.run())
					require.Len(t, queries, 1)
					plan := planOf(t, db, queries[0])
					if tc.index != "" {
						assert.Contains(t, plan, tc.index)
					}
					assert.NotContains(t, plan, "Seq Scan on heartbeats")
					assert.NotContains(t, plan, "SCAN h\n")
					assert.NotContains(t, plan, "SCAN heartbeats")
					if tc.name != "the export" {
						// The export sorts the heartbeats of one moment by their ids
						assert.NotContains(t, plan, "Sort")
						assert.NotContains(t, plan, "TEMP B-TREE")
					}
				})
			}
		})
	}
}

func TestSQLRepository_CreateGivesHeartbeatsIDsThatGrow(t *testing.T) {
	forEachBackend(t, func(t *testing.T, b backend) {
		var previous string
		for range 20 {
			created, err := b.svc.Create(context.Background(), &heartbeat.CreateUpdateDto{MonitorID: b.monitorA, Status: shared.MonitorStatusUp})
			require.NoError(t, err)
			assert.Equal(t, uuid.Version(7), uuid.MustParse(created.ID).Version())
			assert.Greater(t, created.ID, previous)
			previous = created.ID
		}
	})
}
