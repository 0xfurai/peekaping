package executor

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// An install with many monitors makes many checks a second. At the default log level, only a
// failed one writes a line.
func TestExecutors_LogOnlyFailedChecksAtInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/down" {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	httpMonitor := func(path string) *Monitor {
		return &Monitor{Name: "site", Type: "http", Timeout: 5, Config: fmt.Sprintf(
			`{"url": %q, "method": "GET", "encoding": "json", "accepted_statuscodes": ["2XX"], "authMethod": "none"}`, server.URL+path)}
	}
	pushMonitor := func(lastPush time.Time) *Monitor {
		return &Monitor{Name: "job", Type: "push", Interval: 60, LastHeartbeat: &shared.HeartBeatModel{Status: shared.MonitorStatusUp, Time: lastPush}}
	}
	newHTTP := func(logger *zap.SugaredLogger) Executor { return NewHTTPExecutor(logger) }
	newTCP := func(logger *zap.SugaredLogger) Executor { return NewTCPExecutor(logger) }
	newPush := func(logger *zap.SugaredLogger) Executor { return NewPushExecutor(logger) }

	for _, tc := range []struct {
		name        string
		newExecutor func(*zap.SugaredLogger) Executor
		monitor     *Monitor
		up          bool
	}{
		{"http up", newHTTP, httpMonitor("/up"), true},
		{"http down", newHTTP, httpMonitor("/down"), false},
		{"tcp up", newTCP, tcpMonitor(t, server.Listener.Addr().String()), true},
		{"tcp down", newTCP, tcpMonitor(t, closed.Addr().String()), false},
		{"push in time", newPush, pushMonitor(time.Now()), true},
		{"push late", newPush, pushMonitor(time.Now().Add(-time.Hour)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.DebugLevel)

			result := tc.newExecutor(zap.New(core).Sugar()).Execute(context.Background(), tc.monitor, nil)

			// A push in time has no result: the push itself recorded the heartbeat
			assert.Equal(t, tc.up, result == nil || result.Status == shared.MonitorStatusUp)
			atInfo := logs.Filter(func(e observer.LoggedEntry) bool { return e.Level >= zapcore.InfoLevel }).All()
			if tc.up {
				assert.Empty(t, atInfo)
			} else {
				require.Len(t, atInfo, 1)
				assert.Contains(t, atInfo[0].Message, tc.monitor.Name, "the line says which monitor failed")
			}
		})
	}
}
