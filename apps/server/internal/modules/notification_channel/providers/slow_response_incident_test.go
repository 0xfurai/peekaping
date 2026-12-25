package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// sentRequests keeps the path and the JSON body of each request, and answers it with 200
type sentRequests struct {
	paths  []string
	bodies []map[string]any
}

func (s *sentRequests) RoundTrip(req *http.Request) (*http.Response, error) {
	var body map[string]any
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		return nil, err
	}
	s.paths = append(s.paths, req.URL.Path)
	s.bodies = append(s.bodies, body)
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: req}, nil
}

// A location's slow response opens an incident of its own, not the monitor's outage's or another
// location's, and its recovery closes that one whatever the monitor's status is.
func TestIncidentProvidersCloseASlowResponseOnItsRecovery(t *testing.T) {
	log := zap.NewNop().Sugar()
	cases := []struct {
		name   string
		config string
		sender func(client *http.Client) goldenSender
		opens  func(t *testing.T, path string, body map[string]any)
		closes func(t *testing.T, path string, body map[string]any)
	}{
		{
			name:   "pagerduty",
			config: `{"pagerduty_integration_key":"key","pagerduty_integration_url":"https://example.com/enqueue","pagerduty_auto_resolve":"resolve"}`,
			sender: func(client *http.Client) goldenSender { return NewPagerDutySender(log, nil, client) },
			opens: func(t *testing.T, _ string, body map[string]any) {
				assert.Equal(t, "trigger", body["event_action"])
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["dedup_key"])
			},
			closes: func(t *testing.T, _ string, body map[string]any) {
				assert.Equal(t, "resolve", body["event_action"])
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["dedup_key"])
			},
		},
		{
			name:   "pagertree",
			config: `{"integrationUrl":"https://example.com/int","autoResolve":true}`,
			sender: func(client *http.Client) goldenSender { return NewPagerTreeSender(log, client) },
			opens: func(t *testing.T, _ string, body map[string]any) {
				assert.Equal(t, "create", body["event_type"])
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["id"])
			},
			closes: func(t *testing.T, _ string, body map[string]any) {
				assert.Equal(t, "resolve", body["event_type"])
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["id"])
			},
		},
		{
			name:   "opsgenie",
			config: `{"region":"us","api_key":"key","priority":3}`,
			sender: func(client *http.Client) goldenSender { return NewOpsgenieSender(log, client) },
			opens: func(t *testing.T, path string, body map[string]any) {
				assert.Equal(t, "/v2/alerts", path)
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["alias"])
				assert.Equal(t, "P3", body["priority"])
			},
			closes: func(t *testing.T, path string, _ map[string]any) {
				assert.Equal(t, "/v2/alerts/Peekaping/mon-1/slow-response/probe-eu/close", path)
			},
		},
		{
			name:   "grafana_oncall",
			config: `{"grafana_oncall_url":"https://example.com/oncall"}`,
			sender: func(client *http.Client) goldenSender { return NewGrafanaOncallSender(log, client) },
			opens: func(t *testing.T, _ string, body map[string]any) {
				assert.Equal(t, "alerting", body["state"])
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["alert_uid"])
			},
			closes: func(t *testing.T, _ string, body map[string]any) {
				assert.Equal(t, "ok", body["state"])
				assert.Equal(t, "Peekaping/mon-1/slow-response/probe-eu", body["alert_uid"])
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sent := &sentRequests{}
			sender := tc.sender(&http.Client{Transport: sent})
			send := func(notice shared.SlowResponseNotice) {
				t.Helper()
				m := &monitor.Model{ID: "mon-1", Type: "http", Name: "Public API", Status: shared.MonitorStatusDown, SlowResponseNotice: &notice}
				require.NoError(t, sender.Send(context.Background(), tc.config, "the message", m, nil))
			}

			send(shared.SlowResponseNotice{ProbeID: "probe-eu"})
			require.Len(t, sent.bodies, 1)
			tc.opens(t, sent.paths[0], sent.bodies[0])

			send(shared.SlowResponseNotice{ProbeID: "probe-eu", Recovered: true})
			require.Len(t, sent.bodies, 2)
			tc.closes(t, sent.paths[1], sent.bodies[1])
		})
	}
}
