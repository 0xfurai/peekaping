package kumaimport

import (
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"

	"github.com/stretchr/testify/assert"
)

func webSocketRow(more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaRow("websocket-upgrade", kumaimporttest.Row{"url": "wss://live.example.com", "accepted_statuscodes_json": `["1000"]`})
	for column, value := range more {
		r[column] = value
	}
	return r
}

func TestMonitor_WebSocketSettings(t *testing.T) {
	plain := map[string]any{"url": "wss://live.example.com", "headers": "", "subprotocols": "", "ignore_tls_errors": false,
		"ignore_accept_header": false}
	for _, tc := range []struct {
		name  string
		row   kumaimporttest.Row
		want  map[string]any
		notes []string
	}{
		{"subprotocols and a wrong accept header",
			kumaimporttest.Row{"ws_subprotocol": "graphql-ws, mqtt ", "ws_ignore_sec_websocket_accept_header": 1},
			map[string]any{"subprotocols": "graphql-ws,mqtt", "ignore_accept_header": true}, []string{}},
		{"headers, with a Host", kumaimporttest.Row{"headers": `{"Host": "a.example.com", "X-Key": "k"}`},
			map[string]any{"headers": `{"Host": "a.example.com", "X-Key": "k"}`}, []string{}},
		{"headers Kuma can't read", kumaimporttest.Row{"headers": `{"X-Key": `}, nil, []string{droppedNote("headers", "")}},
		{"basic auth wins over a header", kumaimporttest.Row{"auth_method": "basic", "basic_auth_user": "ann", "basic_auth_pass": "pw",
			"headers": `{"authorization": "other"}`},
			map[string]any{"headers": `{"Authorization":"Basic YW5uOnB3"}`}, []string{changedNote("auth_method", "basic", "header")}},
		{"basic auth without credentials", kumaimporttest.Row{"auth_method": "basic"}, nil, []string{}},
		{"bearer auth", kumaimporttest.Row{"auth_method": "bearer", "bearer_token": "t"},
			map[string]any{"headers": `{"Authorization":"Bearer t"}`}, []string{changedNote("auth_method", "bearer", "header")}},
		{"TLS errors count unless the method is mTLS", kumaimporttest.Row{"ignore_tls": 1}, nil, []string{}},
		{"mTLS with only a CA", kumaimporttest.Row{"auth_method": "mtls", "tls_ca": "CA", "ignore_tls": 1},
			map[string]any{"ignore_tls_errors": true}, []string{droppedNote("tls_ca", "")}},
		{"other close codes", kumaimporttest.Row{"accepted_statuscodes_json": `["1000","1006"]`}, nil,
			[]string{droppedNote("accepted_statuscodes", "1000, 1006")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := map[string]any{}
			for key, value := range plain {
				want[key] = value
			}
			for key, value := range tc.want {
				want[key] = value
			}

			config, notes := configOf(t, webSocketRow(tc.row))

			assert.Equal(t, want, config)
			assert.Equal(t, tc.notes, notes)
		})
	}
}

// AC3: a monitor that couldn't sign in is left out and named, and its secrets are not
func TestMonitor_WebSocketLeftOut(t *testing.T) {
	for _, row := range []kumaimporttest.Row{
		{"auth_method": "oauth2-cc", "oauth_client_secret": "hush"},
		{"auth_method": "mtls", "tls_cert": "hush", "tls_key": "hush"},
		{"url": "https://hush.example.com"},
	} {
		note := leftOut(t, webSocketRow(row))

		assert.Equal(t, NoteSkippedInvalid, note.Kind)
		assert.NotEmpty(t, note.Reason)
		assert.NotContains(t, note.Reason, "hush")
	}
}

// AC6: a manual monitor shows after the import what Kuma showed
func TestMonitor_ManualStatus(t *testing.T) {
	turned := changedNote("upside_down", "true", "false")
	paused := changedNote("manual_status", "pending", "paused")
	for _, tc := range []struct {
		name       string
		status     any
		upsideDown bool
		want       string
		active     bool
		notes      []string
	}{
		{"up", 1, false, "up", true, []string{}},
		{"down", 0, false, "down", true, []string{}},
		{"up, turned around", 1, true, "down", true, []string{turned}},
		{"down, turned around", 0, true, "up", true, []string{turned}},
		{"never set", nil, false, "up", false, []string{paused}},
		{"pending", 2, false, "up", false, []string{paused}},
		{"pending, turned around", 2, true, "up", false, []string{paused, turned}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, notes := came(t, kumaRow("manual", kumaimporttest.Row{"manual_status": tc.status, "upside_down": tc.upsideDown}))

			assert.JSONEq(t, `{"status":"`+tc.want+`"}`, string(m.Config))
			assert.Equal(t, tc.active, m.Active)
			assert.False(t, m.UpsideDown)
			assert.Equal(t, tc.notes, said(notes))
		})
	}
}
