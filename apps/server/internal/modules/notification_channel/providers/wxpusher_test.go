package providers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"reflect"
	"strings"
	"testing"
)

type wxPusherTransport func(*http.Request) (*http.Response, error)

func (f wxPusherTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const wxPusherFixture = `{"spt":"SPT_example"}`

func TestWxPusherSend(t *testing.T) {
	const accepted = `{"code":1000,"data":[{"code":1000}]}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		ok     bool
	}{
		{"accepted", 200, accepted, true},
		{"explicit success", 200, `{"success":true,"code":1000,"data":[{"code":1000}]}`, true},
		{"explicit failure", 200, `{"success":false,"code":1000,"data":[{"code":1000}]}`, false},
		{"recipient failure", 200, `{"code":1000,"data":[{"success":false,"code":1000}]}`, false},
		{"redirect", 307, accepted, false},
		{"rate limited", 429, accepted, false},
		{"transport error", 0, "", false},
		{"invalid JSON", 200, "SPT_example", false},
		{"multiple documents", 200, accepted + accepted, false},
		{"oversized", 200, accepted + strings.Repeat(" ", 65536), false},
		{"API error", 200, `{"code":1001,"msg":"SPT_example","data":[{"code":1000}]}`, false},
		{"recipient error", 200, `{"code":1000,"data":[{"code":1001,"msg":"SPT_example"}]}`, false},
		{"missing result", 200, `{"code":1000}`, false},
		{"multiple recipients", 200, `{"code":1000,"data":[{"code":1000},{"code":1000}]}`, false},
		{"string code", 200, `{"code":1000,"data":[{"code":"1000"}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: wxPusherTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls != 1 || r.Method != http.MethodPost || r.URL.String() != "https://wxpusher.zjiecode.com/api/send/message/simple-push" || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("unexpected request")
				}
				var payload map[string]any
				want := map[string]any{
					"spt": "SPT_example", "contentType": float64(1),
					"summary": "[Peekaping] Monitor DOWN",
					"content": "[Peekaping] Monitor DOWN\nOpen Peekaping for details.",
				}
				if json.NewDecoder(r.Body).Decode(&payload) != nil || !reflect.DeepEqual(payload, want) {
					t.Fatal("unexpected payload")
				}
				if tc.status == 0 {
					return nil, errors.New("SPT_example")
				}
				header := http.Header{"Location": {"https://redirect.invalid/"}}
				return &http.Response{StatusCode: tc.status, Header: header, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			s := NewWxPusherSender(client)
			m := &monitor.Model{Name: "private", Config: "private"}
			hb := &heartbeat.Model{Status: shared.MonitorStatusDown, Msg: "private"}
			err := s.Send(t.Context(), wxPusherFixture, "private", m, hb)
			if calls != 1 || client.CheckRedirect != nil || (err == nil) != tc.ok {
				t.Fatalf("unexpected result or shared client mutation: %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "SPT_example") {
				t.Fatal("token in error")
			}
		})
	}
}

func TestWxPusherConfig(t *testing.T) {
	s := NewWxPusherSender(&http.Client{Transport: wxPusherTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected request")
		return nil, nil
	})})
	cfg, err := s.Unmarshal("{}")
	if err != nil || reflect.TypeOf(cfg) != reflect.TypeOf(&WxPusherConfig{}) {
		t.Fatal("the registry must be able to inspect an empty config")
	}
	if err := s.Validate(wxPusherFixture); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []string{`{`, `{}`, `{"spt":"SPT_"}`, `{"spt":"APP_example"}`, `{"spt":"SPT_one,SPT_two"}`, `{"spt":["SPT_example"]}`} {
		if s.Validate(cfg) == nil || s.Send(t.Context(), cfg, "", nil, nil) == nil {
			t.Fatal("invalid token accepted")
		}
	}
}

func TestWxPusherEvent(t *testing.T) {
	for _, tc := range []struct {
		monitor *monitor.Model
		beat    *heartbeat.Model
		want    string
	}{
		{nil, nil, "Monitor alert"},
		{nil, &heartbeat.Model{Status: shared.MonitorStatusUp}, "Monitor UP"},
		{nil, &heartbeat.Model{Status: shared.MonitorStatusPending}, "Monitor PENDING"},
		{nil, &heartbeat.Model{Status: shared.MonitorStatusMaintenance}, "Monitor MAINTENANCE"},
		{nil, &heartbeat.Model{Status: 99}, "Monitor status changed"},
		{&monitor.Model{}, &heartbeat.Model{Msg: "This is a test notification from Peekaping"}, "Test notification"},
		{&monitor.Model{ExpiringDomain: "private.invalid"}, nil, "Domain expiry warning"},
		{&monitor.Model{Type: shared.MonitorTypeProbe, Status: shared.MonitorStatusDown}, nil, "Probe DOWN"},
		{&monitor.Model{SlowResponseNotice: &shared.SlowResponseNotice{}}, nil, "Slow response"},
		{&monitor.Model{SlowResponseNotice: &shared.SlowResponseNotice{Recovered: true}}, nil, "Response time back to normal"},
	} {
		if got := wxPusherEvent(tc.monitor, tc.beat, "private"); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestWxPusherNotice(t *testing.T) {
	for message, want := range map[string]string{
		"🚨 Certificate Expiry Warning\n\nMonitor: private":  "Certificate expiry warning",
		"Peekaping has not checked private since yesterday": "Monitor checks stopped",
		"Peekaping is checking private again":               "Monitor checks resumed",
	} {
		if got := wxPusherEvent(&monitor.Model{}, nil, message); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
