package apitest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"peekaping/internal/modules/monitor"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pacedMonitor is a monitor's interval and timeout, as a response gives them
type pacedMonitor struct {
	Interval int `json:"interval"`
	Timeout  int `json:"timeout"`
}

// PP-369: a PATCH reads the monitor and checks what it changes against the values it read, so two
// PATCHes at once must not each pass against the same old values and store a pair the rules refuse
// (a timeout over 0.8 times the interval). A PATCH reads the monitor with its row held, and the
// other waits for it. PostgreSQL needs this: SQLite has one writer at a time anyway.
//
// The monitor is at interval 60 and timeout 16. A PATCH of the interval to 20 and a PATCH of the
// timeout to 48 each pass alone (20/16 and 60/48), and together make 20/48, which the rules refuse.
// The first PATCH is stopped just after its read of the monitor, while the second one runs: the
// second can't read beside the first, so it ends after the first commits, and is checked against
// what the first stored.
func TestMonitorsAPI_Patch_TwoPatchesAtOnceCantStoreAPairTheRulesRefuse(t *testing.T) {
	parallel(t)
	interval, timeout := 20, 48
	for name, race := range map[string]struct {
		first    monitor.PartialUpdateDto
		second   map[string]any
		wantPair pacedMonitor
	}{
		"interval first, timeout second": {
			first:    monitor.PartialUpdateDto{Interval: &interval},
			second:   map[string]any{"timeout": timeout},
			wantPair: pacedMonitor{Interval: 20, Timeout: 16},
		},
		"timeout first, interval second": {
			first:    monitor.PartialUpdateDto{Timeout: &timeout},
			second:   map[string]any{"interval": interval},
			wantPair: pacedMonitor{Interval: 60, Timeout: 48},
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newPostgresApp(t)
			id := a.createHTTPMonitor(t, "Raced", "")
			workspaceID := a.firstWorkspace(t)

			var secondCode int
			hook := &stopMidway{
				// The first PATCH's read of the monitor
				matches: func(query string) bool {
					return strings.HasPrefix(query, "SELECT") && strings.Contains(query, "workspace_suspended") && strings.Contains(query, "m.id = '"+id+"'")
				},
				others: []func(){func() {
					secondCode = a.request(t, http.MethodPatch, monitorsPath+"/"+id, race.second, a.asAdmin).Code
				}},
			}
			a.hookQueries(t, hook)

			ctx := context.WithValue(context.Background(), midway{}, true)
			require.NoError(t, a.container.Invoke(func(monitors monitor.Service) error {
				_, err := monitors.UpdatePartial(ctx, workspaceID, id, &race.first, false)
				return err
			}))
			hook.done.Wait()

			require.True(t, hook.fired.Load(), "the first PATCH read the monitor")
			assert.Equal(t, http.StatusBadRequest, secondCode, "the second PATCH is checked against what the first stored")
			assert.Equal(t, race.wantPair, decode[pacedMonitor](t, a.request(t, http.MethodGet, monitorsPath+"/"+id, nil, a.asAdmin), http.StatusOK))
		})
	}
}

// PP-369: a PATCH that sets the push token changes a column with a unique index, and PostgreSQL then
// takes the strongest row lock for the write (FOR UPDATE), which a hold taken before it as FOR NO
// KEY UPDATE would have to be raised to. A probe assignment that has linked the monitor (a row that
// refers to it, which holds the monitor's row against that lock) and then updates the monitor waits
// for the PATCH, which waits for the assignment: a deadlock. The PATCH holds the row with the strong
// lock from the start, so it waits for the assignment before it holds anything.
func TestMonitorsAPI_Patch_APushTokenPatchBesideAProbeAssignmentDoesntDeadlock(t *testing.T) {
	parallel(t)
	a := newPostgresApp(t)
	id := a.createHTTPMonitor(t, "Tokened", "")
	frankfurt := a.probeThatRuns(t, "Frankfurt", "http")

	var patchCode int
	hook := &stopMidway{
		// The assignment's first link of the monitor to a probe
		matches: func(query string) bool { return strings.Contains(query, `INSERT INTO "monitor_probes"`) },
		others: []func(){func() {
			patchCode = a.request(t, http.MethodPatch, monitorsPath+"/"+id, map[string]any{"push_token": "patched-push-token"}, a.asAdmin).Code
		}},
	}
	a.hookQueries(t, hook)

	ctx := context.WithValue(context.Background(), midway{}, true)
	require.NoError(t, a.container.Invoke(func(monitors monitor.Service) error {
		_, err := monitors.AssignProbeToAllAnyWorkspace(ctx, frankfurt.ID, nil, nil)
		return err
	}))
	hook.done.Wait()

	require.True(t, hook.fired.Load(), "the assignment linked the monitor")
	assert.Equal(t, http.StatusOK, patchCode)
}
