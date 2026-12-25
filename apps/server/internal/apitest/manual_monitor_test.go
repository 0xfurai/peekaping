package apitest

import (
	"net/http"
	"testing"
	"time"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func manualMonitorBody(name, status string) map[string]any {
	return map[string]any{
		"type": "manual", "name": name, "interval": 60, "retry_interval": 60, "timeout": 16, "active": true,
		// A manual monitor ignores its retries: Down is what a person said it is
		"max_retries": 3, "notification_ids": []string{}, "config": `{"status":"` + status + `"}`,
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
	becomes := func(status shared.MonitorStatus, message string) {
		t.Helper()
		require.Eventually(t, func() bool {
			beats := a.storedHeartbeats(t, monitorID)
			return len(beats) > 0 && beats[len(beats)-1].Status == status
		}, 15*time.Second, 50*time.Millisecond)
		beats := a.storedHeartbeats(t, monitorID)
		latest := beats[len(beats)-1]
		assert.Equal(t, message, latest.Msg)
		assert.Equal(t, shared.LocalProbeID, latest.ProbeID)
		assert.True(t, latest.Important)
		assert.True(t, latest.Notified, "a change a person makes notifies like any other")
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
