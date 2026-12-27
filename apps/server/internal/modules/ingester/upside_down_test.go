package ingester

import (
	"testing"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The retries, the location rule and the notifications of an upside-down monitor follow the status
// it counts, not the one its check found
func TestIngest_UpsideDown(t *testing.T) {
	ti := newTestIngester()
	for i, s := range []struct {
		found, want shared.MonitorStatus
		retries     int
		notified    bool
	}{
		{found: down, want: up, notified: true}, // the first heartbeat
		{found: down, want: up},
		{found: up, want: pending, retries: 1},
		{found: up, want: down, retries: 2, notified: true},
		{found: up, want: down, retries: 3},
		{found: maintenance, want: maintenance},
		{found: down, want: up},
		{found: up, want: pending, retries: 1},
		{found: down, want: up},
	} {
		result := checkResult(monitorSettings{maxRetries: 1}, s.found)
		result.MonitorUpsideDown = true

		require.NoError(t, ti.ingest(t, result), "step %d", i+1)

		got := ti.heartbeats.latest()
		assert.Equal(t, s.want, got.Status, "step %d: status", i+1)
		assert.Equal(t, s.retries, got.Retries, "step %d: retries", i+1)
		assert.Equal(t, s.notified, got.Notified, "step %d: notified", i+1)
		assert.Equal(t, s.want, *ti.locations.records[i].Status, "step %d: the location's status", i+1)
	}
}

func TestIngest_UpsideDownAcrossLocations(t *testing.T) {
	ti := newTestIngester(runningOn("a", "b"))
	settings := monitorSettings{locationRule: shared.LocationRuleAll}
	for i, s := range []struct {
		probe       string
		found, want shared.MonitorStatus
	}{
		{"a", down, up},
		{"b", down, up},
		{"a", up, up}, // it passes on one probe only
		{"b", up, down},
	} {
		result := checkResult(settings, s.found)
		result.ProbeID, result.MonitorUpsideDown = s.probe, true

		require.NoError(t, ti.ingest(t, result), "step %d", i+1)

		assert.Equal(t, s.want, *ti.locations.recorded, "step %d: the monitor's status", i+1)
	}
}
