package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/version"

	"go.uber.org/zap"
)

// OpsgenieConfig holds the configuration for Opsgenie notifications
type OpsgenieConfig struct {
	Region   string `json:"region" validate:"required,oneof=us eu"`
	ApiKey   string `json:"api_key" validate:"required" secret:"true"`
	Priority int    `json:"priority" validate:"omitempty,min=1,max=5"`
}

// OpsgenieSender handles sending notifications to Opsgenie
type OpsgenieSender struct {
	logger *zap.SugaredLogger
	client *http.Client
}

// NewOpsgenieSender creates a new OpsgenieSender
func NewOpsgenieSender(logger *zap.SugaredLogger, client *http.Client) *OpsgenieSender {
	return &OpsgenieSender{
		logger: logger,
		client: client,
	}
}

func (o *OpsgenieSender) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[OpsgenieConfig](configJSON)
}

func (o *OpsgenieSender) Validate(configJSON string) error {
	cfg, err := o.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	return GenericValidator(cfg.(*OpsgenieConfig))
}

// getOpsgenieURL returns the appropriate Opsgenie API URL based on region
func (o *OpsgenieSender) getOpsgenieURL(region string) string {
	switch region {
	case "us":
		return "https://api.opsgenie.com/v2/alerts"
	case "eu":
		return "https://api.eu.opsgenie.com/v2/alerts"
	default:
		return "https://api.opsgenie.com/v2/alerts"
	}
}

// getPriority converts the priority to Opsgenie's format. It is 0 for a channel that sets none.
func (o *OpsgenieSender) getPriority(priority int) string {
	if priority == 0 {
		return "P3" // Default priority
	}
	return fmt.Sprintf("P%d", priority)
}

// Send sends a notification to Opsgenie
func (o *OpsgenieSender) Send(
	ctx context.Context,
	configJSON string,
	message string,
	monitor *monitor.Model,
	heartbeat *heartbeat.Model,
) error {
	cfgAny, err := o.Unmarshal(configJSON)
	if err != nil {
		return fmt.Errorf("failed to unmarshal config: %w", err)
	}
	cfg := cfgAny.(*OpsgenieConfig)

	baseURL := o.getOpsgenieURL(cfg.Region)
	textMsg := "Peekaping Alert"

	if heartbeat == nil {
		return o.sendWithoutHeartbeat(ctx, cfg, baseURL, message, monitor, textMsg)
	}

	monitorName := unknownMonitorName
	if monitor != nil {
		monitorName = monitor.Name
	}

	// Handle status changes
	switch heartbeat.Status {
	case shared.MonitorStatusDown:
		return o.sendDownAlert(ctx, cfg, baseURL, message, monitorName, monitorName, textMsg)
	case shared.MonitorStatusUp:
		if monitor == nil {
			return fmt.Errorf("monitor is nil, cannot close alert")
		}
		return o.sendUpAlert(ctx, cfg, baseURL, monitorName)
	default:
		o.logger.Warnf("Unknown heartbeat status: %d", heartbeat.Status)
		return nil
	}
}

// sendWithoutHeartbeat sends what isn't about an outage: a probe's change, a slow response, a domain's
// expiry or a test
func (o *OpsgenieSender) sendWithoutHeartbeat(ctx context.Context, cfg *OpsgenieConfig, baseURL, message string, monitor *monitor.Model, textMsg string) error {
	if alias, status, ok := monitor.SlowResponseIncident(); ok {
		return o.sendSlowResponseAlert(ctx, cfg, baseURL, message, monitor.Name, alias, status)
	}
	switch {
	case monitor.IsProbeEvent():
		// The status of the probe's stand-in monitor says whether it went offline or came back online
		return o.sendProbeAlert(ctx, cfg, baseURL, message, monitor, textMsg)
	case monitor.IsDomainExpiry():
		return o.sendDownAlert(ctx, cfg, baseURL, message, domainAlertTitle(monitor), domainAlertID(monitor), textMsg)
	default:
		return o.sendTestNotification(ctx, cfg, baseURL, message)
	}
}

// sendTestNotification sends a test notification
func (o *OpsgenieSender) sendTestNotification(ctx context.Context, cfg *OpsgenieConfig, baseURL, message string) error {
	data := map[string]any{
		"message":  message,
		"alias":    "peekaping-notification-test",
		"source":   "Peekaping",
		"priority": "P5",
	}

	return o.postToOpsgenie(ctx, cfg, baseURL, data)
}

// sendProbeAlert opens the alert of a probe that went offline, and closes it when the probe is back
// online. Its alias is the probe's id, the same form as PagerDuty's dedup key.
func (o *OpsgenieSender) sendProbeAlert(ctx context.Context, cfg *OpsgenieConfig, baseURL, message string, probe *monitor.Model, textMsg string) error {
	alias := fmt.Sprintf("Peekaping/%s", probe.ID)

	switch probe.Status {
	case shared.MonitorStatusDown:
		return o.sendDownAlert(ctx, cfg, baseURL, message, probe.Name, alias, textMsg)
	case shared.MonitorStatusUp:
		return o.sendUpAlert(ctx, cfg, baseURL, alias)
	default:
		o.logger.Warnf("Unknown probe status: %d", probe.Status)
		return nil
	}
}

// sendSlowResponseAlert opens the alert with this alias when the monitor's checks became slow, and
// closes it when the response time is back to normal
func (o *OpsgenieSender) sendSlowResponseAlert(ctx context.Context, cfg *OpsgenieConfig, baseURL, message, monitorName, alias string, status shared.MonitorStatus) error {
	if status == shared.MonitorStatusUp {
		return o.sendUpAlert(ctx, cfg, baseURL, alias)
	}
	return o.sendDownAlert(ctx, cfg, baseURL, message, monitorName, alias, "Peekaping Slow Response")
}

// sendDownAlert sends an alert when monitor is down
func (o *OpsgenieSender) sendDownAlert(ctx context.Context, cfg *OpsgenieConfig, baseURL, message, name, alias, textMsg string) error {
	data := map[string]any{
		"message":     fmt.Sprintf("%s: %s", textMsg, name),
		"alias":       alias,
		"description": message,
		"source":      "Peekaping",
		"priority":    o.getPriority(cfg.Priority),
	}

	return o.postToOpsgenie(ctx, cfg, baseURL, data)
}

// sendUpAlert closes the alert with this alias when its monitor is Up, or its probe is back online
func (o *OpsgenieSender) sendUpAlert(ctx context.Context, cfg *OpsgenieConfig, baseURL, alias string) error {
	// Create close URL
	closeURL := fmt.Sprintf("%s/%s/close?identifierType=alias", baseURL, url.PathEscape(alias))

	data := map[string]any{
		"source": "Peekaping",
	}

	return o.postToOpsgenie(ctx, cfg, closeURL, data)
}

// postToOpsgenie makes a POST request to Opsgenie API
func (o *OpsgenieSender) postToOpsgenie(ctx context.Context, cfg *OpsgenieConfig, url string, data map[string]any) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON data: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("GenieKey %s", cfg.ApiKey))
	req.Header.Set("User-Agent", "Peekaping-Opsgenie/"+version.Version)

	o.logger.Debugf("Sending Opsgenie request to: %s", logHost(url))
	o.logger.Debugf("Request body: %s", string(jsonData))

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request to Opsgenie: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Opsgenie API returned status code %d", resp.StatusCode)
	}

	o.logger.Infof("Successfully sent Opsgenie notification, status: %d", resp.StatusCode)
	return nil
}
