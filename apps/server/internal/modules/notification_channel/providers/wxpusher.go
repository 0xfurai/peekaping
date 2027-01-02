package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"regexp"
	"strings"
)

type WxPusherConfig struct {
	SPT string `json:"spt" secret:"true"`
}

type WxPusherSender struct {
	client *http.Client
}

func NewWxPusherSender(client *http.Client) *WxPusherSender {
	// Keep the guarded transport and timeout, but never forward the token to a redirect.
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &WxPusherSender{client: &c}
}

func (s *WxPusherSender) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[WxPusherConfig](configJSON)
}

var wxPusherToken = regexp.MustCompile(`^SPT_[a-zA-Z0-9_-]+$`)

func wxPusherConfig(configJSON string) (*WxPusherConfig, error) {
	cfg, err := GenericUnmarshal[WxPusherConfig](configJSON)
	if err != nil || !wxPusherToken.MatchString(cfg.SPT) {
		return nil, errors.New("WxPusher requires one personal token starting with SPT_")
	}
	return cfg, nil
}

func (s *WxPusherSender) Validate(configJSON string) error {
	_, err := wxPusherConfig(configJSON)
	return err
}

// Only send fixed labels. Monitor names, raw messages and URLs can contain credentials.
func wxPusherEvent(m *monitor.Model, hb *heartbeat.Model, message string) string {
	switch {
	case hb != nil:
		if wxPusherTest(m, hb) {
			return "Test notification"
		}
		return "Monitor " + wxPusherStatus(hb.Status)
	case m.IsProbeEvent():
		return "Probe " + wxPusherStatus(m.Status)
	case m.IsDomainExpiry():
		return "Domain expiry warning"
	case m != nil && m.SlowResponseNotice != nil:
		if m.SlowResponseNotice.Recovered {
			return "Response time back to normal"
		}
		return "Slow response"
	default:
		return wxPusherNotice(message)
	}
}

// Certificate and stale-monitor events have no heartbeat or structured event kind.
// If the listener changes its wording, fall back to a generic alert.
func wxPusherNotice(message string) string {
	switch {
	case strings.HasPrefix(message, "🚨 Certificate Expiry Warning\n"):
		return "Certificate expiry warning"
	case strings.HasPrefix(message, "Peekaping has not checked "):
		return "Monitor checks stopped"
	case strings.HasPrefix(message, "Peekaping is checking "):
		return "Monitor checks resumed"
	default:
		return "Monitor alert"
	}
}

func wxPusherTest(m *monitor.Model, hb *heartbeat.Model) bool {
	return m != nil && m.ID == "" && hb.Msg == "This is a test notification from Peekaping"
}

func wxPusherStatus(status shared.MonitorStatus) string {
	switch status {
	case shared.MonitorStatusUp:
		return "UP"
	case shared.MonitorStatusDown:
		return "DOWN"
	case shared.MonitorStatusPending:
		return "PENDING"
	case shared.MonitorStatusMaintenance:
		return "MAINTENANCE"
	default:
		return "status changed"
	}
}

func (s *WxPusherSender) Send(ctx context.Context, configJSON, message string, m *monitor.Model, hb *heartbeat.Model) error {
	cfg, err := wxPusherConfig(configJSON)
	if err != nil {
		return err
	}
	summary := "[Peekaping] " + wxPusherEvent(m, hb, message)
	payload, err := json.Marshal(map[string]any{
		"spt":         cfg.SPT,
		"contentType": 1,
		"summary":     summary,
		"content":     summary + "\nOpen Peekaping for details.",
	})
	if err != nil {
		return errors.New("could not encode WxPusher notification")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://wxpusher.zjiecode.com/api/send/message/simple-push", bytes.NewReader(payload))
	if err != nil {
		return errors.New("could not create WxPusher request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return errors.New("could not send WxPusher notification")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WxPusher returned HTTP %d", resp.StatusCode)
	}
	return wxPusherResult(resp.Body)
}

type wxPusherOutcome struct {
	Code    int   `json:"code"`
	Success *bool `json:"success"`
}

func (o wxPusherOutcome) accepted() bool {
	return o.Code == 1000 && (o.Success == nil || *o.Success)
}

func wxPusherResult(body io.Reader) error {
	const limit = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	var result struct {
		wxPusherOutcome
		Data []wxPusherOutcome `json:"data"`
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &result) != nil {
		return errors.New("invalid WxPusher response")
	}
	// A successful request can still fail for the recipient.
	if !result.accepted() || len(result.Data) != 1 || !result.Data[0].accepted() {
		return errors.New("WxPusher did not confirm acceptance for one recipient")
	}
	return nil
}
