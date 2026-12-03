package providers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"peekaping/internal/modules/heartbeat"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSMTPServer accepts SMTP sessions on localhost and records the commands clients send,
// with the message data. net/smtp only sends PLAIN credentials unencrypted to localhost.
type fakeSMTPServer struct {
	listener net.Listener
	sessions chan string
}

func startFakeSMTPServer(t *testing.T) *fakeSMTPServer {
	t.Helper()
	return startFakeSMTPServerOn(t, "127.0.0.1:0")
}

func startFakeSMTPServerOn(t *testing.T, addr string) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	s := &fakeSMTPServer{listener: listener, sessions: make(chan string, 1)}
	t.Cleanup(func() { _ = listener.Close() })
	go s.serve()
	return s
}

func (s *fakeSMTPServer) port() int {
	return s.listener.Addr().(*net.TCPAddr).Port
}

func (s *fakeSMTPServer) serve() {
	conn, err := s.listener.Accept()
	if err != nil {
		return
	}
	defer conn.Close()

	var transcript strings.Builder
	defer func() { s.sessions <- transcript.String() }()
	reader := bufio.NewReader(conn)
	reply := func(text string) { _, _ = fmt.Fprintf(conn, "%s\r\n", text) }
	readLine := func() (string, bool) {
		text, err := reader.ReadString('\n')
		if err != nil {
			return "", false
		}
		text = strings.TrimRight(text, "\r\n")
		transcript.WriteString(text + "\n")
		return text, true
	}

	reply("220 smtp.example.com ESMTP")
	for {
		command, ok := readLine()
		if !ok {
			return
		}
		verb, _, _ := strings.Cut(command, " ")
		switch strings.ToUpper(verb) {
		case "EHLO":
			reply("250-smtp.example.com")
			reply("250 AUTH PLAIN")
		case "AUTH":
			reply("235 2.7.0 Authentication successful")
		case "MAIL", "RCPT":
			reply("250 2.1.0 OK")
		case "DATA":
			reply("354 End data with <CR><LF>.<CR><LF>")
			for {
				data, ok := readLine()
				if !ok {
					return
				}
				if data == "." {
					break
				}
			}
			reply("250 2.0.0 OK: queued")
		case "QUIT":
			reply("221 2.0.0 Bye")
			return
		default:
			reply("502 5.5.2 Command not recognized")
		}
	}
}

// smtpConfig is an SMTP channel's config without its server, which tests fill in
const smtpConfig = `{"username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com"}`

// smtpSecureConfig is smtpConfig with the SSL/TLS switch on
const smtpSecureConfig = `{"smtp_secure": true, "username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com"}`

// emailGoldenCases have no sender; they all use EmailSender. Their configs leave out the
// SMTP server, which the test fills in.
var emailGoldenCases = []goldenCase{
	{name: "smtp_down", event: downEvent, config: smtpConfig},
	{name: "smtp_templates_up", event: upEvent,
		config: `{"username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com", "custom_subject": "[{{ status }}] {{ name }}", "custom_body": "{{ name }} is {{ status }}: {{ msg }} ({{ ping }} ms)"}`},
	{name: "smtp_certificate_expiry", event: certExpiryEvent, config: smtpConfig},
	// Several To addresses, and a trailing comma that leaves an empty entry
	{name: "smtp_several_to", event: downEvent,
		config: `{"username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com, backup@example.com,"}`},
	// CC is in the headers and gets RCPT TO
	{name: "smtp_cc", event: downEvent,
		config: `{"username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com", "cc": "lead@example.com,ops@example.com"}`},
	// BCC gets RCPT TO and is named in no header
	{name: "smtp_bcc", event: downEvent,
		config: `{"username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com", "cc": "lead@example.com", "bcc": "audit@example.com, boss@example.com"}`},
	// A subject with non-ASCII text is an RFC 2047 encoded word
	{name: "smtp_non_ascii_subject", event: upEvent,
		config: `{"username": "alerts@example.com", "password": "smtp-pass", "from": "Überwachung <alerts@example.com>", "to": "oncall@example.com", "custom_subject": "{{ name }} ist wieder erreichbar ✓", "custom_body": "{{ name }}: {{ msg }}"}`},
}

// emailTestSender is an EmailSender with the clock and the Message-ID fixed, so that the Date and
// Message-ID headers of a golden session do not change
func emailTestSender() *EmailSender {
	sender := NewEmailSender(nopLogger())
	sender.now = func() time.Time { return time.Date(2026, time.October, 17, 9, 30, 0, 0, time.UTC) }
	sender.newMessageID = func() string { return "0123456789abcdef01234567" }
	return sender
}

// TestEmailSender_SendGoldenRequests sends each case's notification to a fake SMTP server and
// compares the SMTP session with its golden file
func TestEmailSender_SendGoldenRequests(t *testing.T) {
	for _, tc := range emailGoldenCases {
		t.Run(tc.name, func(t *testing.T) {
			server := startFakeSMTPServer(t)
			config := withSMTPServer(t, tc.config, server.port())
			sender := emailTestSender()
			message, mon, hb := goldenNotification(tc.event)

			require.NoError(t, sender.Validate(config), "the case's config must pass validation, as the listener checks it first")
			require.NoError(t, sender.Send(context.Background(), config, message, mon, hb))

			assertGolden(t, tc.name, <-server.sessions)
		})
	}
}

// TestEmailSender_SendToIPv6Host checks that an IPv6 address works as the SMTP host, bare or in brackets
func TestEmailSender_SendToIPv6Host(t *testing.T) {
	if l, err := net.Listen("tcp", "[::1]:0"); err != nil {
		t.Skipf("no IPv6 loopback: %v", err)
	} else {
		_ = l.Close()
	}
	for _, host := range []string{"::1", "[::1]"} {
		t.Run(host, func(t *testing.T) {
			server := startFakeSMTPServerOn(t, "[::1]:0")
			config := strings.Replace(withSMTPServer(t, emailGoldenCases[1].config, server.port()), "127.0.0.1", host, 1)
			message, mon, hb := goldenNotification(emailGoldenCases[1].event)

			require.NoError(t, NewEmailSender(nopLogger()).Send(context.Background(), config, message, mon, hb))

			assert.Contains(t, <-server.sessions, "EHLO")
		})
	}
}

// TestEmailSender_SendWithoutAMonitor checks that a template that names the monitor renders, and
// doesn't panic, when the notification has none
func TestEmailSender_SendWithoutAMonitor(t *testing.T) {
	for _, withHeartbeat := range []*heartbeat.Model{nil, goldenDown, goldenUp} {
		server := startFakeSMTPServer(t)
		config := withSMTPServer(t, emailGoldenCases[1].config, server.port())

		require.NotPanics(t, func() {
			assert.NoError(t, NewEmailSender(nopLogger()).Send(context.Background(), config, "A message with no monitor", nil, withHeartbeat))
		})
		assert.Contains(t, <-server.sessions, "A message with no monitor")
	}
}

// withSMTPServer points an SMTP config at the fake server
func withSMTPServer(t *testing.T, config string, port int) string {
	t.Helper()
	require.True(t, strings.HasPrefix(config, "{"))
	return fmt.Sprintf(`{"smtp_host": "127.0.0.1", "smtp_port": %d, %s`, port, config[1:])
}

// TestEmailSender_SecureSpeaksTLSFirst checks that the SSL/TLS switch wraps the connection in TLS
// from the first byte: against a server that answers in the clear, the send must fail in the TLS
// handshake, not in an SMTP exchange as it would if the switch only asked for STARTTLS
func TestEmailSender_SecureSpeaksTLSFirst(t *testing.T) {
	server := startFakeSMTPServer(t)
	config := withSMTPServer(t, smtpSecureConfig, server.port())

	err := NewEmailSender(nopLogger()).Send(context.Background(), config, "Monitor is down", testMonitor(), testHeartbeat())

	require.Error(t, err, "the fake server answers in the clear, so the TLS handshake must fail")
	assert.NotContains(t, err.Error(), "STARTTLS")
}

func TestEmailSender_SendStopsAtContextDeadline(t *testing.T) {
	// The server accepts the connection but never greets the client
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = conn.Read(make([]byte, 1))
		}
	}()
	config := withSMTPServer(t, smtpConfig, listener.Addr().(*net.TCPAddr).Port)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = NewEmailSender(nopLogger()).Send(ctx, config, goldenDown.Msg, goldenMonitor, goldenDown)

	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 5*time.Second)
}

// sessionMessage is the message the client sent in the DATA command of a recorded SMTP session
func sessionMessage(t *testing.T, session string) string {
	t.Helper()
	_, afterData, ok := strings.Cut(session, "\nDATA\n")
	require.True(t, ok, "the session has no DATA command:\n%s", session)
	data, _, ok := strings.Cut(afterData, "\n.\nQUIT")
	require.True(t, ok, "the message does not end with a lone dot:\n%s", session)
	return data
}

// TestEmailSender_SubjectWithLineBreaksAddsNoHeader is PP-405: the subject template is {{ msg }}
// and a push monitor's msg is free text, so whoever has the push URL chooses it
func TestEmailSender_SubjectWithLineBreaksAddsNoHeader(t *testing.T) {
	server := startFakeSMTPServer(t)
	config := withSMTPServer(t, `{"username": "alerts@example.com", "password": "smtp-pass", "from": "alerts@example.com", "to": "oncall@example.com", "custom_subject": "{{ msg }}"}`, server.port())
	message := "line one\r\nBcc: x@evil.example\r\nX-Injected: yes\r\n\r\nbody"

	require.NoError(t, NewEmailSender(nopLogger()).Send(context.Background(), config, message, goldenMonitor, goldenDown))

	session := <-server.sessions
	parsed, err := mail.ReadMessage(strings.NewReader(sessionMessage(t, session)))
	require.NoError(t, err)
	assert.Empty(t, parsed.Header.Get("Bcc"), "the subject added a header")
	assert.Empty(t, parsed.Header.Get("X-Injected"), "the subject added a header")
	assert.Equal(t, []string{"<alerts@example.com>"}, parsed.Header["From"], "From must stay in the header block")
	assert.Equal(t, []string{"<oncall@example.com>"}, parsed.Header["To"])
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "line one Bcc: x@evil.example X-Injected: yes body", subject, "each run of line breaks is one space")
	assert.Empty(t, parsed.Header.Get("Auto-Submitted"), "an alert is not marked as auto-generated mail")
	assert.NotContains(t, session, "RCPT TO:<x@evil.example>")
}

// TestEmailSender_RefusesAnAddressThatIsEmptyOrHasALineBreak checks that the send fails, and that
// nothing is sent, when an address would add a header or an SMTP command
func TestEmailSender_RefusesAnAddressThatIsEmptyOrHasALineBreak(t *testing.T) {
	for name, fields := range map[string]string{
		"a From that is empty":           `"from": "  ", "to": "oncall@example.com"`,
		"a From with a line break":       `"from": "alerts@example.com\r\nBcc: x@evil.example", "to": "oncall@example.com"`,
		"a To with a line break":         `"from": "alerts@example.com", "to": "oncall@example.com\r\nBcc: x@evil.example"`,
		"a To that is only a comma":      `"from": "alerts@example.com", "to": " , "`,
		"a CC with a line break":         `"from": "alerts@example.com", "to": "oncall@example.com", "cc": "a@example.com\nBcc: x@evil.example"`,
		"a BCC with a line break":        `"from": "alerts@example.com", "to": "oncall@example.com", "bcc": "a@example.com\rx@evil.example"`,
		"an address that does not parse": `"from": "alerts@example.com", "to": "oncall@example.com, not an address"`,
	} {
		t.Run(name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer listener.Close()
			var accepted atomic.Int32
			go func() {
				for {
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					accepted.Add(1)
					_ = conn.Close()
				}
			}()
			config := withSMTPServer(t, `{"username": "alerts@example.com", "password": "smtp-pass", `+fields+`}`, listener.Addr().(*net.TCPAddr).Port)

			err = NewEmailSender(nopLogger()).Send(context.Background(), config, "Monitor is down", goldenMonitor, goldenDown)

			require.Error(t, err)
			assert.Zero(t, accepted.Load(), "the sender must not connect")
		})
	}
}

// TestEmailSender_BodyLineBreaksStayInTheBody checks that a body with a bare CR, a bare LF, a
// header-like line and a long line reaches the server as the lines of a body that follows the header block
func TestEmailSender_BodyLineBreaksStayInTheBody(t *testing.T) {
	server := startFakeSMTPServer(t)
	config := withSMTPServer(t, smtpConfig, server.port())
	message := "first\rBcc: x@evil.example\nsecond\r\n\r\n" + strings.Repeat("long ", 100)

	require.NoError(t, NewEmailSender(nopLogger()).Send(context.Background(), config, message, goldenMonitor, goldenDown))

	parsed, err := mail.ReadMessage(strings.NewReader(sessionMessage(t, <-server.sessions)))
	require.NoError(t, err)
	assert.Empty(t, parsed.Header.Get("Bcc"))
	body, err := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(body), "first\nBcc: x@evil.example\nsecond\n\nlong long"), "got %q", body)
}
