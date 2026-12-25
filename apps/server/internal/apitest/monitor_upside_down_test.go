package apitest

import (
	"net/http"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type upsideDownMonitor struct {
	ID               string `json:"id"`
	UpsideDown       bool   `json:"upside_down"`
	SlowResponseMode string `json:"slow_response_mode"`
}

func (a *app) upsideDownOf(t *testing.T, id string) upsideDownMonitor {
	t.Helper()
	return decode[upsideDownMonitor](t, a.request(t, http.MethodGet, monitorsPath+"/"+id, nil, a.asAdmin), http.StatusOK)
}

func TestMonitorUpsideDown_RoundTrips(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		a := newAppWithAdmin(t, backend)
		body := httpMonitorBody("Closed port", "")

		plain := decode[upsideDownMonitor](t, a.request(t, http.MethodPost, monitorsPath, body, a.asAdmin), http.StatusCreated)
		assert.False(t, a.upsideDownOf(t, plain.ID).UpsideDown, "a create without it")

		made := decode[upsideDownMonitor](t, a.request(t, http.MethodPost, monitorsPath, with(body, "upside_down", true), a.asAdmin), http.StatusCreated)
		assert.True(t, made.UpsideDown, "the response to the create")
		assert.True(t, a.upsideDownOf(t, made.ID).UpsideDown, "and what is stored")
		path := monitorsPath + "/" + made.ID

		for _, step := range []struct {
			name, method string
			body         map[string]any
			want         bool
		}{
			{"a full update without it keeps it", http.MethodPut, body, true},
			{"a partial update without it keeps it", http.MethodPatch, map[string]any{"name": "Renamed"}, true},
			{"a partial update turns it off", http.MethodPatch, map[string]any{"upside_down": false}, false},
			{"and on", http.MethodPatch, map[string]any{"upside_down": true}, true},
			{"a full update turns it off", http.MethodPut, with(body, "upside_down", false), false},
			{"and on again", http.MethodPut, with(body, "upside_down", true), true},
		} {
			got := decode[upsideDownMonitor](t, a.request(t, step.method, path, step.body, a.asAdmin), http.StatusOK)
			assert.Equal(t, step.want, got.UpsideDown, step.name)
			assert.Equal(t, step.want, a.upsideDownOf(t, made.ID).UpsideDown, step.name+": stored")
		}
	})
}

func TestMonitorUpsideDown_IsRefusedWithSlowResponseAlerts(t *testing.T) {
	a := newAppWithAdmin(t)
	const message = "Invalid slow_response: slow response alerts don't work on an upside-down monitor, which is Up when its check fails: turn one of them off"
	slow := with(with(httpMonitorBody("Slow", ""), "slow_response_mode", "fixed"), "slow_response_threshold_ms", 500)
	turned := with(httpMonitorBody("Turned", ""), "upside_down", true)
	slowPath := monitorsPath + "/" + decode[created](t, a.request(t, http.MethodPost, monitorsPath, slow, a.asAdmin), http.StatusCreated).ID
	turnedPath := monitorsPath + "/" + decode[created](t, a.request(t, http.MethodPost, monitorsPath, turned, a.asAdmin), http.StatusCreated).ID

	for _, c := range []call{
		{"create with both", http.MethodPost, monitorsPath, with(slow, "upside_down", true)},
		{"full update with both", http.MethodPut, turnedPath, with(slow, "upside_down", true)},
		{"full update that keeps the alerts", http.MethodPut, slowPath, turned},
		{"full update that keeps it upside down", http.MethodPut, turnedPath, slow},
		{"partial update of a monitor with alerts", http.MethodPatch, slowPath, map[string]any{"upside_down": true}},
		{"partial update of an upside-down monitor", http.MethodPatch, turnedPath, map[string]any{"slow_response_mode": "fixed", "slow_response_threshold_ms": 500}},
	} {
		w := a.request(t, c.method, c.path, c.body, a.asAdmin)

		assert.Equal(t, http.StatusBadRequest, w.Code, c.name+": "+w.Body.String())
		assert.Equal(t, message, errorMessage(t, w.Body.Bytes()), c.name)
	}

	swapped := decode[upsideDownMonitor](t, a.request(t, http.MethodPatch, slowPath, map[string]any{"upside_down": true, "slow_response_mode": "off"}, a.asAdmin), http.StatusOK)
	assert.True(t, swapped.UpsideDown, "one update can swap them")
	assert.Equal(t, "off", swapped.SlowResponseMode)
}

// The API's push URL takes an upside-down monitor Down, with the message of the push, and an
// interval without a push brings it back Up
func TestMonitorUpsideDown_APushTakesItDownAndSilenceBringsItUp(t *testing.T) {
	a := newAppWithAdmin(t)
	id := decode[created](t, a.request(t, http.MethodPost, monitorsPath,
		with(pushMonitorBody("Disk alarm", "alarm-token"), "upside_down", true), a.asAdmin), http.StatusCreated).ID
	a.checkEverySecond(t, id)

	require.Equal(t, http.StatusOK, a.request(t, http.MethodGet, "/api/v1/push/alarm-token?msg=disk%20full", nil).Code)
	beats := a.storedHeartbeats(t, id)
	require.Len(t, beats, 1)
	assert.Equal(t, shared.MonitorStatusDown, beats[0].Status)
	assert.Equal(t, "disk full (upside down)", beats[0].Msg)

	a.startLeaderJobs(t, "replica-a")
	require.Eventually(t, func() bool { return len(a.storedHeartbeats(t, id)) >= 3 }, 15*time.Second, 50*time.Millisecond)
	for _, beat := range a.storedHeartbeats(t, id)[1:] {
		assert.Equal(t, shared.MonitorStatusUp, beat.Status)
		assert.Equal(t, "No push received in time (upside down)", beat.Msg)
	}
}

// A probe sends what its check found, and the server turns it around once
func TestMonitorUpsideDown_OnARemoteProbe(t *testing.T) {
	a := newSingleApp(t)
	target := newCheckTarget(t)
	frankfurt := a.createProbe(t, map[string]any{"name": "Frankfurt"})
	id := decode[created](t, a.request(t, http.MethodPost, monitorsPath,
		with(with(monitorOfTarget("Should be closed", target.URL+"/admin", frankfurt.ID), "upside_down", true), "max_retries", 0), a.asAdmin), http.StatusCreated).ID
	a.checkEverySecond(t, id)

	a.startProbe(t, frankfurt.Token)

	statusIs := func(want shared.MonitorStatus) func() bool {
		return func() bool {
			beats := a.heartbeatsOf(t, id)
			return len(beats) > 0 && beats[len(beats)-1].Status == want
		}
	}
	require.Eventually(t, func() bool { return len(a.heartbeatsOf(t, id)) > 0 }, 20*time.Second, 50*time.Millisecond)
	assert.Equal(t, shared.MonitorStatusDown, a.heartbeatsOf(t, id)[0].Status, "the target answers")

	target.Close()
	require.Eventually(t, statusIs(shared.MonitorStatusUp), 20*time.Second, 50*time.Millisecond, "nothing answers any more")
}

func TestMonitorUpsideDown_IsExportedAndImported(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	turned := docHTTPMonitor("m1", "Turned")
	turned.UpsideDown = true

	a.imported(t, with0(docOf(), turned, docHTTPMonitor("m2", "Plain")), target.owner)

	exported := a.exportDocument(t, target.owner)
	assert.True(t, monitorNamed(t, exported, "Turned").UpsideDown)
	assert.False(t, monitorNamed(t, exported, "Plain").UpsideDown)
}
