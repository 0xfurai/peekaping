package apitest

import (
	"net/http"
	"testing"
	"time"

	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func manualMonitorBody(name, status string) map[string]any {
	return map[string]any{
		"type": "manual", "name": name, "interval": 60, "retry_interval": 60, "timeout": 16, "active": true,
		// A manual monitor ignores its retries and upside-down mode: its status is what a person said it is
		"max_retries": 3, "upside_down": true, "notification_ids": []string{}, "config": `{"status":"` + status + `"}`,
	}
}

func (a *app) setManualStatus(t *testing.T, monitorID, status string) {
	t.Helper()
	w := a.request(t, http.MethodPatch, "/api/v1/monitors/"+monitorID, map[string]any{"config": `{"status":"` + status + `"}`}, a.asAdmin)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// In the cluster no probe is dealt a manual monitor: the leader api replica records the status a
// person sets, and does so as soon as it is set, not a check interval later.
func TestManualMonitor_TheStatusAPersonSetsIsRecordedRightAway(t *testing.T) {
	a := newAppWithAdmin(t)
	a.startLeaderJobs(t, "replica-a")
	monitorID := decode[created](t, a.request(t, http.MethodPost, "/api/v1/monitors", manualMonitorBody("Office printer", "up"), a.asAdmin), http.StatusCreated).ID
	// Only a change is important, so a periodic check that comes right after one doesn't count
	changes := func() []*heartbeat.Model {
		var important []*heartbeat.Model
		for _, beat := range a.storedHeartbeats(t, monitorID) {
			if beat.Important {
				important = append(important, beat)
			}
		}
		return important
	}
	seen := 0
	becomes := func(status shared.MonitorStatus, message string) {
		t.Helper()
		seen++
		require.Eventually(t, func() bool { return len(changes()) == seen }, 15*time.Second, 50*time.Millisecond)
		change := changes()[seen-1]
		assert.Equal(t, status, change.Status)
		assert.Equal(t, message, change.Msg)
		assert.Equal(t, shared.LocalProbeID, change.ProbeID)
		assert.True(t, change.Notified, "a change a person makes notifies like any other")
	}

	becomes(shared.MonitorStatusUp, "Set to Up by hand")
	a.setManualStatus(t, monitorID, "down")
	becomes(shared.MonitorStatusDown, "Set to Down by hand")
	a.setManualStatus(t, monitorID, "up")
	becomes(shared.MonitorStatusUp, "Set to Up by hand")
}

func TestManualMonitor_RefusesAnUnknownStatus(t *testing.T) {
	a := newAppWithAdmin(t)

	w := a.request(t, http.MethodPost, "/api/v1/monitors", manualMonitorBody("Office printer", "sideways"), a.asAdmin)

	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
}
