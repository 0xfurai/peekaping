// Package smtpclient sends one message through an SMTP server. The notification channels' email
// provider and the account emails (password reset, verification, invites) share it.
package smtpclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"

	"peekaping/internal/hostport"
)

// TLSMode is how the connection to the server is secured
type TLSMode string

const (
	// Opportunistic upgrades with STARTTLS when the server offers it and goes on in the clear
	// when it doesn't. It is what the notification channels have always done.
	Opportunistic TLSMode = "opportunistic"
	// StartTLS upgrades the connection with STARTTLS and fails when the server doesn't offer it
	StartTLS TLSMode = "starttls"
	// TLS wraps the connection in TLS from the first byte (SMTPS, usually port 465)
	TLS TLSMode = "tls"
	// None never uses TLS. It suits a relay on the same host or network.
	None TLSMode = "none"
)

// Server is where to send to, and how
type Server struct {
	Host string
	Port int
	// Auth is nil for a server that needs no login
	Auth smtp.Auth
	// TLS defaults to Opportunistic
	TLS TLSMode
	// Dialer makes the connection. It defaults to a net.Dialer with no settings; the notification
	// channels' sender gives one that dials through the netguard (PP-158), and the account emails'
	// sender, which is the install's own setting, leaves it out.
	Dialer *net.Dialer
	// OnRefused, when set, is called for each recipient the server refuses with a reply. The send
	// goes on without that recipient when another is accepted, and fails with the first refusal
	// when none is.
	OnRefused func(recipient string, err error)
}

// Send delivers msg, the whole message with its headers, from the envelope sender to the
// recipients, and stops when ctx is done. smtp.SendMail has no context or timeout, so a server
// that never answers would hold the send forever.
func Send(ctx context.Context, server Server, from string, to []string, msg []byte) error {
	// The host may be saved with brackets. Neither the address nor the name the server's
	// certificate is checked for, nor the one the client gives its auth, takes them.
	server.Host = hostport.Bare(server.Host)
	addr := hostport.Join(server.Host, server.Port)
	dialer := server.Dialer
	if dialer == nil {
		dialer = &net.Dialer{}
	}
	var conn net.Conn
	var err error
	if server.TLS == TLS {
		tlsDialer := tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: server.Host}}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	// Closing the connection unblocks the SMTP client once ctx is done
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	err = sendOn(conn, server, from, to, msg)
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("failed to send email: %w", ctx.Err())
	}
	return err
}

func sendOn(conn net.Conn, server Server, from string, to []string, msg []byte) error {
	c, err := smtp.NewClient(conn, server.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()

	if err := c.Hello("localhost"); err != nil {
		return err
	}
	if err := secure(c, server); err != nil {
		return err
	}
	if err := login(c, server.Auth); err != nil {
		return err
	}
	if err := deliver(c, server.OnRefused, from, to, msg); err != nil {
		return err
	}
	return c.Quit()
}

// secure upgrades the connection with STARTTLS as the server's TLS mode asks
func secure(c *smtp.Client, server Server) error {
	switch server.TLS {
	case StartTLS:
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("smtp: server doesn't support STARTTLS")
		}
		return c.StartTLS(&tls.Config{ServerName: server.Host})
	case TLS, None:
	default:
		if ok, _ := c.Extension("STARTTLS"); ok {
			return c.StartTLS(&tls.Config{ServerName: server.Host})
		}
	}
	return nil
}

// login logs in with the server's Auth, when it has one
func login(c *smtp.Client, auth smtp.Auth) error {
	if auth == nil {
		return nil
	}
	if ok, _ := c.Extension("AUTH"); !ok {
		return errors.New("smtp: server doesn't support AUTH")
	}
	return c.Auth(auth)
}

// deliver sends the message to the recipients
func deliver(c *smtp.Client, onRefused func(string, error), from string, to []string, msg []byte) error {
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := addRecipients(c, onRefused, to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	return w.Close()
}

// addRecipients names the recipients to the server. A recipient the server refuses with a reply is
// left out and reported to onRefused, as long as another is accepted; when all are refused, the
// first refusal is the error. A failure of the connection is an error at once.
func addRecipients(c *smtp.Client, onRefused func(string, error), to []string) error {
	var firstRefusal error
	accepted := 0
	for _, rcpt := range to {
		err := c.Rcpt(rcpt)
		var reply *textproto.Error
		switch {
		case err == nil:
			accepted++
		case !errors.As(err, &reply):
			return err
		case firstRefusal == nil:
			firstRefusal = err
		}
		if err != nil && onRefused != nil {
			onRefused(rcpt, err)
		}
	}
	if accepted == 0 && firstRefusal != nil {
		return firstRefusal
	}
	return nil
}
