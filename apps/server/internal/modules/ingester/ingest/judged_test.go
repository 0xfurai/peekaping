package ingest_test

import (
	"testing"

	"peekaping/internal/modules/ingester/ingest"
	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
)

func TestResult_Judged(t *testing.T) {
	for name, tc := range map[string]struct {
		upsideDown bool
		found      shared.MonitorStatus
		message    string
		want       shared.MonitorStatus
		wantMsg    string
		wantPing   int
	}{
		"a check that passed is Down":          {true, shared.MonitorStatusUp, "200 - OK", shared.MonitorStatusDown, "200 - OK (upside down)", 40},
		"a check that failed is Up":            {true, shared.MonitorStatusDown, "connection refused", shared.MonitorStatusUp, "connection refused (upside down)", 0},
		"a Pending check failed too":           {true, shared.MonitorStatusPending, "starting", shared.MonitorStatusUp, "starting (upside down)", 0},
		"a result without a message":           {true, shared.MonitorStatusUp, "", shared.MonitorStatusDown, "(upside down)", 40},
		"maintenance stays maintenance":        {true, shared.MonitorStatusMaintenance, "Monitor under maintenance", shared.MonitorStatusMaintenance, "Monitor under maintenance", 40},
		"another monitor's Up is left alone":   {false, shared.MonitorStatusUp, "200 - OK", shared.MonitorStatusUp, "200 - OK", 40},
		"another monitor's Down is left alone": {false, shared.MonitorStatusDown, "timeout", shared.MonitorStatusDown, "timeout", 40},
	} {
		t.Run(name, func(t *testing.T) {
			found := ingest.Result{MonitorUpsideDown: tc.upsideDown, Status: tc.found, Message: tc.message, PingMs: 40}
			before := found

			judged := found.Judged()

			assert.Equal(t, tc.want, judged.Status)
			assert.Equal(t, tc.wantMsg, judged.Message)
			assert.Equal(t, tc.wantPing, judged.PingMs)
			assert.Equal(t, before, found, "the result it was called on is as it was")
			assert.Equal(t, judged, judged.Judged(), "and a turned result isn't turned back")
		})
	}
}

func TestResult_JudgedLeavesTheStatusOfAManualMonitor(t *testing.T) {
	for _, set := range []shared.MonitorStatus{shared.MonitorStatusUp, shared.MonitorStatusDown} {
		found := ingest.Result{MonitorType: shared.MonitorTypeManual, MonitorUpsideDown: true, Status: set, Message: "Set by hand"}

		assert.Equal(t, found, *found.Judged())
	}
}
