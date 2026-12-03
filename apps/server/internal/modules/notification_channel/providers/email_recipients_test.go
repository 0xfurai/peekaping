package providers

import (
	"context"
	"testing"

	"peekaping/internal/smtpclient/smtptest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// emailConfigAt is the config of an SMTP channel that sends to the server
func emailConfigAt(t *testing.T, server *smtptest.Server, from, to, cc, bcc string) string {
	t.Helper()
	return marshal(t, EmailConfig{SMTPHost: "127.0.0.1", SMTPPort: server.Port(), SMTPUsername: "alerts@example.com", SMTPPassword: "smtp-pass",
		SMTPFrom: from, SMTPTo: to, SMTPCC: cc, SMTPBCC: bcc})
}

func sendDown(t *testing.T, sender *EmailSender, config string) error {
	t.Helper()
	return sender.Send(context.Background(), config, "Monitor is down", goldenMonitor, goldenDown)
}

// The web form used to fill CC and BCC with these as real values, and most saved channels have
// them. They are not addresses anybody chose, so the channel must not send to them.
func TestEmailSender_DropsTheFormPlaceholdersOfCCAndBCC(t *testing.T) {
	server := smtptest.Start(t)
	config := emailConfigAt(t, server, "alerts@example.com", "oncall@example.com", "cc@example.com", "bcc@example.com")

	require.NoError(t, sendDown(t, NewEmailSender(nopLogger()), config))

	sent := server.WaitFor(t, 1)[0]
	assert.Equal(t, []string{"oncall@example.com"}, sent.To)
	assert.NotContains(t, sent.Data, "Cc:")
}

func TestEmailSender_KeepsARealAddressThatIsListedWithAPlaceholder(t *testing.T) {
	server := smtptest.Start(t)
	config := emailConfigAt(t, server, "alerts@example.com", "oncall@example.com", "cc@example.com, lead@example.com", "")

	require.NoError(t, sendDown(t, NewEmailSender(nopLogger()), config))

	assert.Equal(t, []string{"oncall@example.com", "cc@example.com", "lead@example.com"}, server.WaitFor(t, 1)[0].To)
}

func TestEmailSender_SkipsACopyEntryThatDoesNotParse(t *testing.T) {
	server := smtptest.Start(t)
	config := emailConfigAt(t, server, "alerts@example.com", "oncall@example.com", "lead@example.com, not an address", "audit@example.com, <broken")
	core, logs := observer.New(zap.WarnLevel)

	require.NoError(t, sendDown(t, NewEmailSender(zap.New(core).Sugar()), config))

	assert.Equal(t, []string{"oncall@example.com", "lead@example.com", "audit@example.com"}, server.WaitFor(t, 1)[0].To)
	assert.Equal(t, 2, logs.Len(), "one warning for CC and one for BCC")
}

func TestEmailSender_ReadsAQuotedNameWithAComma(t *testing.T) {
	server := smtptest.Start(t)
	config := emailConfigAt(t, server, "alerts@example.com", `"Doe, Jane" <jane@example.com>, john@example.com`, "", "")

	require.NoError(t, sendDown(t, NewEmailSender(nopLogger()), config))

	sent := server.WaitFor(t, 1)[0]
	assert.Equal(t, []string{"jane@example.com", "john@example.com"}, sent.To)
	assert.Contains(t, sent.Data, `To: "Doe, Jane" <jane@example.com>, <john@example.com>`)
}

// An address with no domain, such as root for a relay on the same host, worked before the channel
// parsed addresses
func TestEmailSender_UsesAnAddressNoParserTakesAsItIs(t *testing.T) {
	server := smtptest.Start(t)
	config := emailConfigAt(t, server, "root", "root, admin", "", "")

	require.NoError(t, sendDown(t, NewEmailSender(nopLogger()), config))

	sent := server.WaitFor(t, 1)[0]
	assert.Equal(t, "root", sent.From)
	assert.Equal(t, []string{"root", "admin"}, sent.To)
	assert.Contains(t, sent.Data, "From: <root>\r\nTo: <root>, <admin>\r\n")
}

func TestEmailSender_SendsOnceToAnAddressThatIsListedTwice(t *testing.T) {
	server := smtptest.Start(t)
	config := emailConfigAt(t, server, "alerts@example.com", "oncall@example.com, Oncall@Example.com", "ONCALL@example.com, lead@example.com", "lead@example.com")

	require.NoError(t, sendDown(t, NewEmailSender(nopLogger()), config))

	assert.Equal(t, []string{"oncall@example.com", "lead@example.com"}, server.WaitFor(t, 1)[0].To)
}

func TestEmailSender_GoesOnWhenTheServerRefusesOneRecipient(t *testing.T) {
	server := smtptest.Start(t)
	server.RejectRecipient("lead@example.com", "550 5.1.1 <lead@example.com>: user unknown")
	config := emailConfigAt(t, server, "alerts@example.com", "oncall@example.com", "lead@example.com", "")
	core, logs := observer.New(zap.WarnLevel)

	require.NoError(t, sendDown(t, NewEmailSender(zap.New(core).Sugar()), config))

	assert.Equal(t, []string{"oncall@example.com"}, server.WaitFor(t, 1)[0].To)
	logged := loggedText(logs)
	assert.Contains(t, logged, "lead@example.com", "the log names the refused recipient")
	assert.NotContains(t, logged, "user unknown", "and not what the server said")
}

func TestEmailSender_FailsWhenTheServerRefusesEveryRecipient(t *testing.T) {
	server := smtptest.Start(t)
	server.RejectRecipients("550 5.1.1 no")
	config := emailConfigAt(t, server, "alerts@example.com", "oncall@example.com", "lead@example.com", "")

	assert.Error(t, sendDown(t, NewEmailSender(nopLogger()), config))
	assert.Empty(t, server.Messages())
}

// A channel that cannot send is refused when it is saved or tested, not at the first incident
func TestEmailSender_ValidateRefusesAChannelThatCannotSend(t *testing.T) {
	server := smtptest.Start(t)
	base := EmailConfig{SMTPHost: "127.0.0.1", SMTPPort: server.Port(), SMTPUsername: "u", SMTPPassword: "p",
		SMTPFrom: "alerts@example.com", SMTPTo: "oncall@example.com"}
	for name, change := range map[string]func(*EmailConfig){
		"a From with a line break": func(c *EmailConfig) { c.SMTPFrom = "alerts@example.com\r\nBcc: x@evil.example" },
		"a From that is a name":    func(c *EmailConfig) { c.SMTPFrom = "not an address" },
		"a To that is only commas": func(c *EmailConfig) { c.SMTPTo = " , " },
		"a To with a line break":   func(c *EmailConfig) { c.SMTPTo = "a@example.com\nb@example.com" },
		"a To that does not parse": func(c *EmailConfig) { c.SMTPTo = "oncall@example.com, not an address" },
		"a CC with a line break":   func(c *EmailConfig) { c.SMTPCC = "a@example.com\nBcc: x@evil.example" },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := base
			change(&cfg)

			assert.Error(t, NewEmailSender(nopLogger()).Validate(marshal(t, cfg)))
		})
	}
	assert.NoError(t, NewEmailSender(nopLogger()).Validate(marshal(t, base)))
}
