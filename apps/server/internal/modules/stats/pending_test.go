package stats_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/modules/events"
	"peekaping/internal/modules/events/eventstest"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/stats"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// heartbeats publishes heartbeats to a stats service that listens for them
type heartbeats struct {
	t   *testing.T
	bus *eventstest.Bus
}

func listen(t *testing.T, svc stats.Service) heartbeats {
	bus := eventstest.NewBus()
	svc.RegisterEventHandlers(bus)
	return heartbeats{t, bus}
}

func (h heartbeats) publish(monitorID string, status shared.MonitorStatus, ping int, at time.Time) {
	h.t.Helper()
	require.NoError(h.t, events.Publish(context.Background(), h.bus, events.HeartbeatEvent,
		shared.HeartBeatModel{MonitorID: monitorID, Status: status, Ping: ping, Time: at}))
}

func TestPublishedHeartbeatsAreSavedTogether(t *testing.T) {
	forEachBackendCounting(t, func(t *testing.T, svc stats.Service, monitorID string, statements *atomic.Int64) {
		ctx := context.Background()
		published := listen(t, svc)
		minute := time.Date(2026, 10, 17, 10, 30, 0, 0, time.UTC)
		before := statements.Load()

		published.publish(monitorID, shared.MonitorStatusUp, 100, minute)
		published.publish(monitorID, shared.MonitorStatusDown, 0, minute.Add(20*time.Second))
		published.publish(monitorID, shared.MonitorStatusUp, 40, minute.Add(40*time.Second))
		published.publish(monitorID, shared.MonitorStatusMaintenance, 0, minute.Add(50*time.Second))
		published.publish(monitorID, shared.MonitorStatusUp, 10, minute.Add(time.Minute))
		assert.Equal(t, before, statements.Load(), "nothing is written for each heartbeat")
		require.NoError(t, svc.Flush(ctx))
		saved := statements.Load()

		points, err := svc.FindStatsByMonitorIDAndTimeRange(ctx, monitorID, "", minute.Add(-time.Hour), minute.Add(time.Hour), stats.StatMinutely)
		require.NoError(t, err)
		require.Len(t, points, 2)
		assert.Equal(t, bucket{Up: 3, Down: 1, Maintenance: 1, Ping: 70, PingMin: 40, PingMax: 100},
			bucket{points[0].Up, points[0].Down, points[0].Maintenance, points[0].Ping, points[0].PingMin, points[0].PingMax})
		assert.Equal(t, 1, points[1].Up)
		assert.Equal(t, int64(1), statements.Load()-saved, "a read with nothing waiting only reads")

		// Added to what was saved before, and read before it is saved by itself
		published.publish(monitorID, shared.MonitorStatusUp, 10, minute.Add(55*time.Second))
		for _, period := range []stats.StatPeriod{stats.StatMinutely, stats.StatHourly, stats.StatDaily} {
			points, err = svc.FindStatsByMonitorIDAndTimeRange(ctx, monitorID, "", minute.Truncate(24*time.Hour), minute.Add(time.Hour), period)
			require.NoError(t, err)
			require.NotEmpty(t, points)
			up := 4
			if period != stats.StatMinutely {
				up = 5
			}
			assert.Equal(t, up, points[0].Up, period)
			assert.Equal(t, 10.0, points[0].PingMin, period)
			assert.Equal(t, 100.0, points[0].PingMax, period)
		}
	})
}

func TestStatsOfADeletedMonitorDontKeepTheOthersFromBeingSaved(t *testing.T) {
	for name, open := range map[string]func(*testing.T) *bun.DB{"SQLite": sqliteDB, "Postgres": postgresDB} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			db := open(t)
			migrateUp(t, db, migrations.Migrations)
			kept, deleted := insertMonitor(t, db), insertMonitor(t, db)
			svc := stats.NewService(stats.NewSQLRepository(db), zap.NewNop().Sugar())
			published := listen(t, svc)
			now := time.Now().UTC()

			published.publish(kept, shared.MonitorStatusUp, 10, now)
			published.publish(deleted, shared.MonitorStatusUp, 10, now)
			_, err := db.Exec("DELETE FROM monitors WHERE id = ?", deleted)
			require.NoError(t, err)
			require.NoError(t, svc.Flush(ctx))

			var monitorIDs []string
			require.NoError(t, db.NewRaw("SELECT monitor_id FROM stat_minutely").Scan(ctx, &monitorIDs))
			assert.Equal(t, []string{kept}, monitorIDs)
		})
	}
}

func TestDeletingAMonitorsStatsForgetsTheWaitingOnes(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc stats.Service, monitorID string) {
		ctx := context.Background()
		published := listen(t, svc)
		now := time.Now().UTC()

		published.publish(monitorID, shared.MonitorStatusUp, 10, now)
		require.NoError(t, svc.DeleteByMonitorID(ctx, monitorID))
		require.NoError(t, svc.Flush(ctx))

		points, err := svc.FindStatsByMonitorIDAndTimeRange(ctx, monitorID, "", now.Add(-time.Hour), now.Add(time.Hour), stats.StatMinutely)
		require.NoError(t, err)
		assert.Empty(t, points)
	})
}

// memoryRepository keeps what AddToStats is given, or fails
type memoryRepository struct {
	stats.Repository
	fail  atomic.Bool
	calls atomic.Int64
	up    map[stats.StatPeriod]int
}

func (r *memoryRepository) AddToStats(_ context.Context, byPeriod map[stats.StatPeriod][]*stats.Stat) error {
	r.calls.Add(1)
	if r.fail.Load() {
		return errors.New("the database is away")
	}
	for period, added := range byPeriod {
		for _, stat := range added {
			r.up[period] += stat.Up
		}
	}
	return nil
}

func TestCountedHeartbeatsAreSavedByThemselves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &memoryRepository{up: map[stats.StatPeriod]int{}}
		published := listen(t, stats.NewService(repo, zap.NewNop().Sugar()))

		for range 3 {
			published.publish(uuid.NewString(), shared.MonitorStatusUp, 10, time.Now())
			time.Sleep(2 * time.Second)
		}
		assert.Zero(t, repo.calls.Load())
		time.Sleep(5 * time.Second)
		synctest.Wait()

		assert.EqualValues(t, 1, repo.calls.Load(), "in one go, 10 seconds after the first")
		assert.Equal(t, map[stats.StatPeriod]int{stats.StatMinutely: 3, stats.StatHourly: 3, stats.StatDaily: 3}, repo.up)
		time.Sleep(time.Minute)
		synctest.Wait()
		assert.EqualValues(t, 1, repo.calls.Load(), "and nothing is due after that")
	})
}

func TestStatsThatCantBeSavedAreSavedLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		core, logs := observer.New(zap.ErrorLevel)
		repo := &memoryRepository{up: map[stats.StatPeriod]int{}}
		repo.fail.Store(true)
		published := listen(t, stats.NewService(repo, zap.New(core).Sugar()))
		monitorID, minute := uuid.NewString(), time.Now().Truncate(time.Minute)

		published.publish(monitorID, shared.MonitorStatusUp, 10, minute)
		time.Sleep(11 * time.Second)
		synctest.Wait()
		require.EqualValues(t, 1, repo.calls.Load())
		require.Equal(t, 1, logs.Len())
		assert.Contains(t, logs.All()[0].ContextMap()["error"], "the database is away")

		repo.fail.Store(false)
		published.publish(monitorID, shared.MonitorStatusUp, 10, minute)
		time.Sleep(10 * time.Second)
		synctest.Wait()

		assert.EqualValues(t, 2, repo.calls.Load())
		assert.Equal(t, 2, repo.up[stats.StatMinutely], "each heartbeat is counted once")
	})
}
