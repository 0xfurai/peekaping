package modules_test

import (
	"context"
	"testing"
	"time"

	"peekaping/internal/modules/ingester"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace/workspacetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

// An open slow response alert outlives an edit that leaves its settings as they were, so that its
// recovery is still sent, and starts fresh when they change.
func TestMonitorUpdateClearsTheSlowResponseStateOnlyWhenItsSettingsChange(t *testing.T) {
	forEachTxBackend(t, func(t *testing.T, ctx context.Context, db *bun.DB) {
		repo := monitor.NewSQLRepository(db)
		store := ingester.NewSQLSlowResponseStore(db)
		threshold, other := 500, 800
		fixed := shared.SlowResponseModeFixed
		slow := monitor.Model{Type: "http", Name: "Monitor", Interval: 60, Timeout: 10, Active: true, Config: "{}",
			SlowResponseMode: fixed, SlowResponseThresholdMs: &threshold, SlowResponseConsecutive: 3}
		created, err := repo.Create(ctx, workspacetest.ID, &slow)
		require.NoError(t, err)

		full := func(change func(m *monitor.Model)) func() error {
			return func() error {
				m := slow
				change(&m)
				return repo.UpdateFull(ctx, workspacetest.ID, created.ID, &m)
			}
		}
		partial := func(thresholdMs *int) func() error {
			return func() error {
				return repo.UpdatePartial(ctx, workspacetest.ID, created.ID, &monitor.UpdateModel{SlowResponseMode: &fixed, SlowResponseThresholdMs: thresholdMs})
			}
		}
		for _, tc := range []struct {
			name   string
			update func() error
			kept   bool
		}{
			{"a full update of the name", full(func(m *monitor.Model) { m.Name = "Renamed" }), true},
			{"a partial update to the same threshold", partial(&threshold), true},
			{"a partial update to another threshold", partial(&other), false},
			{"a full update to another threshold", full(func(*monitor.Model) {}), false},
			{"a full update that turns it off", full(func(m *monitor.Model) {
				m.SlowResponseMode, m.SlowResponseThresholdMs = shared.SlowResponseModeOff, nil
			}), false},
		} {
			require.NoError(t, store.Upsert(ctx, &ingester.SlowResponseState{MonitorID: created.ID, ProbeID: shared.LocalProbeID, ConsecutiveCount: 3, Alerting: true, UpdatedAt: time.Now()}))

			require.NoError(t, tc.update(), tc.name)

			state, err := store.Get(ctx, created.ID, shared.LocalProbeID)
			require.NoError(t, err)
			assert.Equal(t, tc.kept, state != nil, tc.name)
		}
	})
}
