package providers

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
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
	return GenericValidator(cfg.(*EmailConfig))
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
	server := smtpclient.Server{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Auth: auth, TLS: tlsMode}
	if e.guard != nil {
		server.Dialer = e.guard.Dialer(&net.Dialer{})
	}
	if err := smtpclient.Send(ctx, server, addresses.from.Address, addresses.recipients(), msg); err != nil {
		return err
	}
	e.logger.Infof("Email notification sent successfully")
	return nil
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

// emailAddresses are the addresses of an email, read from the config
type emailAddresses struct {
	from        *mail.Address
	to, cc, bcc []*mail.Address
}

// parseEmailAddresses reads the config's addresses. A line break in one, or an empty From or To,
// is an error.
func parseEmailAddresses(cfg *EmailConfig) (emailAddresses, error) {
	var a emailAddresses
	var err error
	if a.from, err = parseEmailAddress(cfg.SMTPFrom); err != nil {
		return a, fmt.Errorf("the From address is not valid: %w", err)
	}
	for _, field := range []struct {
		name  string
		value string
		into  *[]*mail.Address
	}{{"To", cfg.SMTPTo, &a.to}, {"CC", cfg.SMTPCC, &a.cc}, {"BCC", cfg.SMTPBCC, &a.bcc}} {
		if *field.into, err = parseEmailAddressList(field.value); err != nil {
			return a, fmt.Errorf("the %s addresses are not valid: %w", field.name, err)
		}
	}
	if len(a.to) == 0 {
		return a, errors.New("the To addresses are empty")
	}
	return a, nil
}

// recipients are the addresses of the SMTP session's RCPT TO: To, CC and BCC
func (a emailAddresses) recipients() []string {
	var recipients []string
	for _, list := range [][]*mail.Address{a.to, a.cc, a.bcc} {
		for _, address := range list {
			recipients = append(recipients, address.Address)
		}
	}
	return recipients
}

// buildMessage writes the email. Only To and CC are named in its headers; a blind copy is in the
// session's RCPT TO and nowhere else.
func (e *EmailSender) buildMessage(cfg *EmailConfig, subject, body string) ([]byte, emailAddresses, error) {
	a, err := parseEmailAddresses(cfg)
	if err != nil {
		return nil, a, err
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

// parseEmailAddress reads one address. A line break in it is refused, as is an empty address, so
// that no config can add a header or send to nobody.
func parseEmailAddress(value string) (*mail.Address, error) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, errors.New("an address has a line break")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("an address is empty")
	}
	return mail.ParseAddress(value)
}

// parseEmailAddressList reads addresses that are separated by commas. An empty entry, such as the
// one a trailing comma leaves, is skipped.
func parseEmailAddressList(value string) ([]*mail.Address, error) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, errors.New("an address has a line break")
	}
	var list []*mail.Address
	for _, entry := range strings.Split(value, ",") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		address, err := parseEmailAddress(entry)
		if err != nil {
			return nil, err
		}
		list = append(list, address)
	}
	return list, nil
}
