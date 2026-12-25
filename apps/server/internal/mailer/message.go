package mailer

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"time"
)

// Mail is one email, and Build writes it. The account emails and the SMTP notification channels
// both build theirs with it, so that what a header may hold is decided in one place: no header value
// carries a CR or LF (a subject that did would add headers, or end the header block), and the subject
// is encoded as RFC 2047 does.
//
// Bcc is not a field. A blind copy is a recipient of the SMTP session only; the headers must not
// name it, so the sender adds its address to the RCPT TO list and not to the message.
type Mail struct {
	From *mail.Address
	To   []*mail.Address
	CC   []*mail.Address
	// Subject may be any text; each run of CR and LF in it becomes one space
	Subject string
	// Text is the plain message and HTML, when it is not empty, an alternative to it
	Text, HTML string
	// Date is when the message is written; the zero time means now
	Date time.Time
	// ID is the part of the Message-ID before the "@"; empty means a random one
	ID string
	// AutoSubmitted writes "Auto-Submitted: auto-generated": mail that nobody is meant to answer,
	// and that auto-replies should leave alone. The account emails ask for it. An alert does not:
	// help desks and mail filters drop mail that has it.
	AutoSubmitted bool
}

// ErrBadAddress is why Build refuses a message with no sender, no recipient, or an address that has
// a line break
var ErrBadAddress = errors.New("a message needs a sender and a recipient, and no address may have a line break")

// Build writes the message with CRLF line ends, ready for the DATA command
func (msg Mail) Build() ([]byte, error) {
	if err := msg.checkAddresses(); err != nil {
		return nil, err
	}
	id := msg.ID
	if id == "" {
		var err error
		if id, err = randomID(); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	msg.writeHeaders(&out, id)
	if msg.HTML == "" {
		return msg.writePlain(&out)
	}
	return msg.writeAlternative(&out)
}

// checkAddresses refuses a message with no sender or no recipient, and an address with a line break
func (msg Mail) checkAddresses() error {
	if msg.From == nil || len(msg.To) == 0 {
		return ErrBadAddress
	}
	for _, list := range [][]*mail.Address{{msg.From}, msg.To, msg.CC} {
		for _, address := range list {
			if address == nil || strings.ContainsAny(formatAddress(address), "\r\n") {
				return ErrBadAddress
			}
		}
	}
	return nil
}

func (msg Mail) writeHeaders(out *bytes.Buffer, id string) {
	date := msg.Date
	if date.IsZero() {
		date = time.Now()
	}
	domain := "localhost"
	if _, after, ok := strings.Cut(msg.From.Address, "@"); ok && after != "" {
		domain = after
	}
	header := func(name, value string) { fmt.Fprintf(out, "%s: %s\r\n", name, value) }
	header("From", formatAddress(msg.From))
	header("To", joinAddresses(msg.To))
	if len(msg.CC) > 0 {
		header("Cc", joinAddresses(msg.CC))
	}
	header("Subject", mime.QEncoding.Encode("utf-8", stripLineBreaks(msg.Subject)))
	header("Date", date.UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+id+"@"+domain+">")
	header("MIME-Version", "1.0")
	if msg.AutoSubmitted {
		header("Auto-Submitted", "auto-generated")
	}
}

func (msg Mail) writePlain(out *bytes.Buffer) ([]byte, error) {
	out.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	out.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	if err := writeQuotedPrintable(out, msg.Text); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (msg Mail) writeAlternative(out *bytes.Buffer) ([]byte, error) {
	parts := multipart.NewWriter(out)
	fmt.Fprintf(out, "Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", parts.Boundary())
	for _, part := range []struct{ contentType, body string }{
		{`text/plain; charset="utf-8"`, msg.Text},
		{`text/html; charset="utf-8"`, msg.HTML},
	} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.contentType},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		if err := writeQuotedPrintable(w, part.body); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// formatAddress is the address as a header holds it. An address with no "@" (root, for a relay on
// the same host) is written as it is: mail.Address.String would add an empty domain to it.
func formatAddress(address *mail.Address) string {
	if address.Name == "" && !strings.Contains(address.Address, "@") {
		return "<" + address.Address + ">"
	}
	return address.String()
}

func joinAddresses(list []*mail.Address) string {
	values := make([]string, len(list))
	for i, address := range list {
		values[i] = formatAddress(address)
	}
	return strings.Join(values, ", ")
}

// lineBreaks is a run of CRs and LFs
var lineBreaks = regexp.MustCompile(`[\r\n]+`)

// stripLineBreaks replaces each run of line breaks with one space, so that the words on either side
// stay apart, and trims what is left
func stripLineBreaks(value string) string {
	return strings.TrimSpace(lineBreaks.ReplaceAllString(value, " "))
}

func randomID() (string, error) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

// writeQuotedPrintable writes a body encoded so that no line is long and no byte is 8-bit, with CRLF
// line ends whatever the body used. A body line break cannot end the header block: the headers are
// already written when the body starts.
func writeQuotedPrintable(w interface{ Write([]byte) (int, error) }, body string) error {
	body = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(body)
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(body)); err != nil {
		return err
	}
	return qp.Close()
}
