package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/version"

	liquid "github.com/osteele/liquid"
	"go.uber.org/zap"
)

// What an Apprise channel sends to
const (
	appriseSendToURLs      = "urls"
	appriseSendToConfigKey = "config_key"
)

// maxAppriseResponse bounds how much of an answer is read for its error
const maxAppriseResponse = 64 << 10

// appriseConfigKey is the form of the keys the Apprise API saves configurations under
var appriseConfigKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// AppriseConfig holds the configuration for notifications through an Apprise API server
// (https://github.com/caronc/apprise-api), which the user runs
type AppriseConfig struct {
	ServerURL string `json:"server_url" validate:"required,url" endpoint:"true" urlCredentials:"true" target:"url"`
	// SendTo is which of AppriseURLs and ConfigKey the channel sends to
	SendTo string `json:"send_to" validate:"required,oneof=urls config_key"`
	// AppriseURLs are the services to notify, one URL a line. They hold the services' credentials.
	AppriseURLs string `json:"apprise_urls" validate:"required_if=SendTo urls" secret:"true"`
	// ConfigKey names a configuration saved on the server. Whoever knows it can send with it.
	ConfigKey string `json:"config_key" validate:"required_if=SendTo config_key" secret:"true"`
	// Tags limits a saved configuration to the services with these tags
	Tags          string `json:"tags"`
	Format        string `json:"format" validate:"omitempty,oneof=text markdown html"`
	Title         string `json:"title"`
	CustomMessage string `json:"custom_message"`
}

// services returns the Apprise URLs, one for each line that isn't blank
func (c *AppriseConfig) services() []string {
	var services []string
	for _, line := range strings.Split(c.AppriseURLs, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			services = append(services, line)
		}
	}
	return services
}

// AppriseSender sends notifications through an Apprise API server
type AppriseSender struct {
	logger *zap.SugaredLogger
	client *http.Client
}

// NewAppriseSender creates an AppriseSender
func NewAppriseSender(logger *zap.SugaredLogger, client *http.Client) *AppriseSender {
	return &AppriseSender{logger: logger, client: client}
}

func (a *AppriseSender) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[AppriseConfig](configJSON)
}

func (a *AppriseSender) Validate(configJSON string) error {
	cfgAny, err := a.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	cfg := cfgAny.(*AppriseConfig)
	if err := GenericValidator(cfg); err != nil {
		return err
	}

	if cfg.SendTo == appriseSendToConfigKey {
		if !appriseConfigKey.MatchString(cfg.ConfigKey) {
			return errors.New("config_key may only hold letters, digits, dashes and underscores")
		}
		return nil
	}
	services := cfg.services()
	if len(services) == 0 {
		return errors.New("apprise_urls needs at least one URL")
	}
	// The URLs hold credentials, so the error names one by its place
	for i, service := range services {
		if scheme, _, ok := strings.Cut(service, "://"); !ok || scheme == "" {
			return fmt.Errorf("apprise_urls: URL %d has no service, such as tgram:// or mailto://", i+1)
		}
	}
	return nil
}

// appriseType is the Apprise notification type of an event. Services show it as a color or an icon.
func appriseType(m *monitor.Model, hb *heartbeat.Model) string {
	var status shared.MonitorStatus
	switch {
	case hb != nil:
		status = hb.Status
	case m != nil && m.IsProbeEvent():
		status = m.Status
	default:
		// A certificate or domain expiry notification carries no heartbeat
		return "warning"
	}

	switch status {
	case shared.MonitorStatusDown:
		return "failure"
	case shared.MonitorStatusUp:
		return "success"
	case shared.MonitorStatusPending:
		return "warning"
	default:
		return "info"
	}
}

// render renders text as a template. It gives fallback for text that is left out, and the text as
// it was written when it can't be rendered.
func (a *AppriseSender) render(bindings map[string]any, text, what, fallback string) string {
	if text == "" {
		return fallback
	}
	rendered, err := liquid.NewEngine().ParseAndRenderString(text, bindings)
	if err != nil {
		a.logger.Warnf("Failed to render %s template: %v", what, err)
		return text
	}
	return rendered
}

// appriseNotification is the body of a notify request
type appriseNotification struct {
	URLs   string `json:"urls,omitempty"`
	Tag    string `json:"tag,omitempty"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Type   string `json:"type"`
	Format string `json:"format"`
}

// Send sends a notification through the Apprise API server
func (a *AppriseSender) Send(
	ctx context.Context,
	configJSON string,
	message string,
	monitor *monitor.Model,
	heartbeat *heartbeat.Model,
) error {
	cfgAny, err := a.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	cfg := cfgAny.(*AppriseConfig)

	endpoint, err := url.Parse(cfg.ServerURL)
	if err != nil {
		return fmt.Errorf("invalid Apprise server URL: %w", err)
	}
	endpoint = endpoint.JoinPath("notify")

	bindings := PrepareTemplateBindings(monitor, heartbeat, message)
	notification := appriseNotification{
		Title:  a.render(bindings, cfg.Title, "title", "Peekaping"),
		Body:   a.render(bindings, cfg.CustomMessage, "custom message", message),
		Type:   appriseType(monitor, heartbeat),
		Format: cfg.Format,
	}
	if notification.Format == "" {
		notification.Format = "text"
	}

	a.logger.Infof("Sending Apprise notification to %s", logHost(cfg.ServerURL))
	if cfg.SendTo == appriseSendToConfigKey {
		notification.Tag = strings.TrimSpace(cfg.Tags)
		err = a.post(ctx, endpoint.JoinPath(cfg.ConfigKey), notification)
	} else {
		err = a.postToServices(ctx, endpoint, notification, cfg.services())
	}
	if err != nil {
		return err
	}
	a.logger.Infof("Apprise notification sent successfully to %s", logHost(cfg.ServerURL))
	return nil
}

// postToServices sends the notification to each service in a request of its own, all at once. In
// one request, Apprise skips a URL it can't read and reports success as long as another is valid,
// so an alert would go missing without an error.
func (a *AppriseSender) postToServices(ctx context.Context, endpoint *url.URL, notification appriseNotification, services []string) error {
	if len(services) == 0 {
		return errors.New("the Apprise channel has no URLs to send to")
	}
	errs := make([]error, len(services))
	var wg sync.WaitGroup
	for i, service := range services {
		wg.Go(func() {
			toService := notification
			toService.URLs = service
			if err := a.post(ctx, endpoint, toService); err != nil {
				errs[i] = fmt.Errorf("Apprise URL %d: %w", i+1, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// post makes one notify request
func (a *AppriseSender) post(ctx context.Context, endpoint *url.URL, notification appriseNotification) error {
	payload, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("failed to marshal Apprise payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("failed to create Apprise request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// Without it the server answers with its log as text or HTML
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Peekaping-Apprise/"+version.Version)

	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send Apprise request: %w", err)
	}
	defer resp.Body.Close()
	return appriseResult(resp)
}

// appriseResult is the error an answer of the server stands for. Only 200 means that every service
// took the notification: older servers answer 204 to a key they have no configuration for.
func appriseResult(resp *http.Response) error {
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode == http.StatusNoContent {
		return errors.New("Apprise has no configuration under this key (status 204)")
	}

	// The answer also has the log of the send in "details". It stays out of the error, since a
	// service's log line can repeat its URL.
	var answer struct {
		Error string `json:"error"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxAppriseResponse))
	if err := json.Unmarshal(body, &answer); err != nil || answer.Error == "" {
		return fmt.Errorf("Apprise request failed with status %d", resp.StatusCode)
	}
	return fmt.Errorf("Apprise request failed with status %d: %s", resp.StatusCode, answer.Error)
}
