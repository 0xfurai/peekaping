package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/version"

	"github.com/mailkube/mailkube-go"
	liquid "github.com/osteele/liquid"
	"go.uber.org/zap"
)

// MailkubeConfig holds the configuration of a Mailkube channel, as stored in the DB
type MailkubeConfig struct {
	APIKey    string `json:"api_key" validate:"required" secret:"true"`
	FromEmail string `json:"from_email" validate:"required,email"`
	ToEmail   string `json:"to_email" validate:"required"`
	CCEmail   string `json:"cc_email"`
	BCCEmail  string `json:"bcc_email"`
	Subject   string `json:"subject"`
}

// mailkubeMaxSubject is the longest subject, in characters, the Mailkube API accepts
const mailkubeMaxSubject = 255

type MailkubeSender struct {
	logger *zap.SugaredLogger
	client *http.Client
}

// NewMailkubeSender creates a MailkubeSender
func NewMailkubeSender(logger *zap.SugaredLogger, client *http.Client) *MailkubeSender {
	return &MailkubeSender{logger: logger, client: client}
}

func (s *MailkubeSender) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[MailkubeConfig](configJSON)
}

func (s *MailkubeSender) Validate(configJSON string) error {
	cfgAny, err := s.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	cfg := cfgAny.(*MailkubeConfig)
	if err := GenericValidator(cfg); err != nil {
		return err
	}
	// A list of separators passes "required" but names nobody, which Mailkube refuses
	if len(splitEmails(cfg.ToEmail)) == 0 {
		return errors.New("to_email has no address")
	}
	return nil
}

func (s *MailkubeSender) Send(
	ctx context.Context,
	configJSON string,
	message string,
	m *monitor.Model,
	heartbeat *heartbeat.Model,
) error {
	cfgAny, err := s.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	cfg := cfgAny.(*MailkubeConfig)

	client, err := mailkube.New(
		mailkube.WithAPIKey(cfg.APIKey),
		// Set, so that MAILKUBE_BASE_URL in the server's environment can't send the key elsewhere
		mailkube.WithBaseURL(mailkube.DefaultBaseURL),
		mailkube.WithHTTPClient(s.client),
		mailkube.WithUserAgentSuffix("Peekaping-Mailkube/"+version.Version),
	)
	if err != nil {
		return fmt.Errorf("failed to create Mailkube client: %w", err)
	}

	email, err := client.Emails.Send(ctx, mailkube.SendEmailParams{
		From:    cfg.FromEmail,
		To:      splitEmails(cfg.ToEmail),
		CC:      splitEmails(cfg.CCEmail),
		BCC:     splitEmails(cfg.BCCEmail),
		Subject: mailkubeSubject(cfg.Subject, PrepareTemplateBindings(m, heartbeat, message)),
		Text:    message,
	})
	if err != nil {
		return s.sendError(err)
	}

	s.logger.Infow("Mailkube email sent", "id", email.ID)
	return nil
}

// mailkubeSubject renders the subject template, or gives the default subject when there is none
// or it renders to nothing or fails. Mailkube refuses a subject with a line break or more than
// 255 characters.
func mailkubeSubject(template string, bindings map[string]any) string {
	subject := defaultEmailSubject
	if template != "" {
		rendered, err := liquid.NewEngine().ParseAndRenderString(template, bindings)
		if line := singleLine(rendered); err == nil && line != "" {
			subject = line
		}
	}
	if runes := []rune(subject); len(runes) > mailkubeMaxSubject {
		subject = string(runes[:mailkubeMaxSubject])
	}
	return subject
}

// sendError logs a failed send without the message, and returns the error the listener logs
func (s *MailkubeSender) sendError(err error) error {
	var apiErr *mailkube.APIError
	if errors.As(err, &apiErr) {
		s.logger.Errorw("Mailkube returned an error",
			"status", apiErr.StatusCode, "name", apiErr.ErrorName, "request_id", apiErr.RequestID)
		detail := fmt.Sprintf("%d %s", apiErr.StatusCode, apiErr.ErrorName)
		if apiErr.Message != "" {
			detail += " - " + apiErr.Message
		}
		return fmt.Errorf("Mailkube API error: %s", detail)
	}
	s.logger.Errorw("Failed to send Mailkube email", "error", err)
	return fmt.Errorf("failed to send Mailkube email: %w", err)
}
