package providers

import (
	"context"
	"net"
	"net/smtp"
	"time"

	"peekaping/internal/hostport"
	"peekaping/internal/mailer"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/netguard"
	"peekaping/internal/smtpclient"

	liquid "github.com/osteele/liquid"
	"go.uber.org/zap"
)

// EmailConfig holds the required EmailConfig for email notifications
// Should match the JSON structure stored in the DB
// Example JSON: {"smtp_host":"smtp.example.com","smtp_port":587,"username":"user","password":"pass","from":"noreply@example.com"}
type EmailConfig struct {
	SMTPSecure    bool   `json:"smtp_secure" endpoint:"true"`
	SMTPHost      string `json:"smtp_host" validate:"required" endpoint:"true" target:"host"`
	SMTPPort      int    `json:"smtp_port" validate:"required" endpoint:"true"`
	SMTPUsername  string `json:"username" validate:"required"`
	SMTPPassword  string `json:"password" validate:"required" secret:"true"`
	SMTPFrom      string `json:"from" validate:"required"`
	SMTPTo        string `json:"to" validate:"required"`
	SMTPCC        string `json:"cc"`
	SMTPBCC       string `json:"bcc"`
	CustomSubject string `json:"custom_subject"`
	CustomBody    string `json:"custom_body"`
}

// defaultEmailSubject is the subject of a notification email that has no custom one
const defaultEmailSubject = "Peekaping Notification"

type EmailSender struct {
	logger *zap.SugaredLogger
	// guard refuses a server at an address the install blocks (BLOCK_PRIVATE_TARGETS, PP-158). A nil
	// guard blocks nothing.
	guard *netguard.Guard
	// now and newMessageID give the Date and Message-ID headers; tests replace them. Nil means the
	// clock and a random ID.
	now          func() time.Time
	newMessageID func() string
}

// NewEmailSender creates an EmailSender
func NewEmailSender(logger *zap.SugaredLogger) *EmailSender {
	return NewGuardedEmailSender(logger, nil)
}

// NewGuardedEmailSender creates an EmailSender that connects to its SMTP server through the guard
func NewGuardedEmailSender(logger *zap.SugaredLogger, guard *netguard.Guard) *EmailSender {
	return &EmailSender{logger: logger, guard: guard}
}

func (e *EmailSender) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[EmailConfig](configJSON)
}

func (e *EmailSender) Validate(configJSON string) error {
	cfg, err := e.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	if err := GenericValidator(cfg.(*EmailConfig)); err != nil {
		return err
	}
	// A channel that could not send is refused here, when it is saved or tested, and not at the
	// first incident
	_, err = parseEmailAddresses(cfg.(*EmailConfig))
	return err
}

func (e *EmailSender) Send(
	ctx context.Context,
	configJSON string,
	message string,
	m *monitor.Model,
	heartbeat *heartbeat.Model,
) error {
	cfgAny, err := e.Unmarshal(configJSON)
	if err != nil {
		return err
	}
	cfg := cfgAny.(*EmailConfig)

	engine := liquid.NewEngine()

	bindings := PrepareTemplateBindings(m, heartbeat, message)

	finalSubject := renderOrDefault(engine, cfg.CustomSubject, bindings, defaultEmailSubject)
	finalBody := renderOrDefault(engine, cfg.CustomBody, bindings, message)

	msg, addresses, err := e.buildMessage(cfg, finalSubject, finalBody)
	if err != nil {
		return err
	}
	auth := smtp.PlainAuth("", cfg.SMTPUsername, cfg.SMTPPassword, hostport.Bare(cfg.SMTPHost))
	tlsMode := smtpclient.Opportunistic
	if cfg.SMTPSecure {
		tlsMode = smtpclient.TLS
	}
	server := smtpclient.Server{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Auth: auth, TLS: tlsMode, OnRefused: e.logRefused}
	if e.guard != nil {
		server.Dialer = e.guard.Dialer(&net.Dialer{})
	}
	if err := smtpclient.Send(ctx, server, addresses.from.Address, addresses.recipients(), msg); err != nil {
		return err
	}
	e.logger.Infof("Email notification sent successfully")
	return nil
}

// logRefused logs a recipient the SMTP server refused, with the reply's code and not its text,
// which echoes the address
func (e *EmailSender) logRefused(recipient string, err error) {
	e.logger.Warnw("The SMTP server refused a recipient", "recipient", recipient, "reason", mailer.Describe(err))
}

// renderOrDefault renders a template, and gives fallback when there is none or it does not render
func renderOrDefault(engine *liquid.Engine, template string, bindings map[string]any, fallback string) string {
	if template == "" {
		return fallback
	}
	rendered, err := engine.ParseAndRenderString(template, bindings)
	if err != nil {
		return fallback
	}
	return rendered
}

// buildMessage writes the email. Only To and CC are named in its headers; a blind copy is in the
// session's RCPT TO and nowhere else.
func (e *EmailSender) buildMessage(cfg *EmailConfig, subject, body string) ([]byte, emailAddresses, error) {
	a, err := parseEmailAddresses(cfg)
	if err != nil {
		return nil, a, err
	}
	for field, skipped := range map[string]int{"CC": a.skippedCC, "BCC": a.skippedBCC} {
		if skipped > 0 {
			e.logger.Warnw("Left out addresses that are not email addresses", "field", field, "count", skipped)
		}
	}
	now := e.now
	if now == nil {
		now = time.Now
	}
	var id string
	if e.newMessageID != nil {
		id = e.newMessageID()
	}
	msg, err := mailer.Mail{From: a.from, To: a.to, CC: a.cc, Subject: subject, Text: body, Date: now(), ID: id}.Build()
	return msg, a, err
}
