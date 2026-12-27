package kumaimport

import (
	"encoding/base64"
	"strings"
	"unicode"
)

// webSocketConfig is the config of a WebSocket monitor. Peekaping's is Up once the connection opens.
// Kuma's then also judges the code the connection closes with, which is 1000 for every server that
// answers the close.
func webSocketConfig(b *monitorBuild) {
	b.config["url"] = strings.TrimSpace(b.r.text("url"))
	b.config["subprotocols"] = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, b.r.text("ws_subprotocol"))
	b.config["ignore_accept_header"] = b.r.flag("ws_ignore_sec_websocket_accept_header")
	b.config["ignore_tls_errors"] = false
	h := b.headers(true)
	if h.values == nil {
		// Kuma connects without headers that it can't read
		b.dropped("headers", "")
		h = &headers{values: map[string]string{}}
	}
	b.webSocketAuth(h)
	b.config["headers"] = h.text()
	var codes []string
	if err := b.r.decode("accepted_statuscodes_json", &codes); err != nil || len(codes) != 1 || codes[0] != "1000" {
		b.dropped("accepted_statuscodes", strings.Join(codes, ", "))
	}
}

// webSocketAuth turns the credentials into a header, which is all that Kuma does with them too. A
// monitor that signs in another way stays behind, since without it the monitor would only be Down.
func (b *monitorBuild) webSocketAuth(h *headers) {
	switch method := b.r.text("auth_method"); method {
	case "basic":
		user, password := b.r.text("basic_auth_user"), b.r.text("basic_auth_pass")
		if user != "" || password != "" {
			b.authorization(h, method, "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
		}
	case "bearer":
		if token := b.r.text("bearer_token"); token != "" {
			b.authorization(h, method, "Bearer "+token)
		}
	case "oauth2-cc":
		b.fail("auth_method must be none, basic or bearer: OAuth2 isn't supported for WebSocket")
	case "mtls":
		b.webSocketTLS()
	}
}

// webSocketTLS maps the mTLS method, the only one with which Kuma heeds the TLS settings for a
// WebSocket
func (b *monitorBuild) webSocketTLS() {
	if b.r.text("tls_cert") != "" || b.r.text("tls_key") != "" {
		b.fail("auth_method must be none, basic or bearer: client certificates aren't supported for WebSocket")
		return
	}
	if b.r.text("tls_ca") != "" {
		b.dropped("tls_ca", "")
	}
	b.config["ignore_tls_errors"] = b.r.flag("ignore_tls")
}

// authorization sets the header in place of one that the monitor has of its own, as Kuma does for a
// WebSocket
func (b *monitorBuild) authorization(h *headers, method, value string) {
	for name := range h.values {
		if strings.EqualFold(name, "Authorization") {
			delete(h.values, name)
		}
	}
	h.set("Authorization", value)
	b.changed("auth_method", method, "header")
}

// The statuses of a manual monitor in Kuma. Any other, and none at all, is pending.
const (
	kumaDown = 0
	kumaUp   = 1
)

// manualConfig is the status Kuma shows. Upside-down mode turns it around in Kuma and does nothing
// to a manual monitor of Peekaping, so the status itself is turned.
func manualConfig(b *monitorBuild) {
	up := b.r.integer("manual_status") != kumaDown
	if pendingManual(b.r) {
		// Peekaping has no pending manual monitor, so this one waits, paused, for someone to set it
		up = true
		b.changed("manual_status", "pending", "paused")
	} else if b.out.UpsideDown {
		up = !up
	}
	if b.out.UpsideDown {
		b.changed("upside_down", "true", "false")
		b.out.UpsideDown = false
	}
	b.config["status"] = "down"
	if up {
		b.config["status"] = "up"
	}
}

// pendingManual reports whether the row is a manual monitor without a status
func pendingManual(r row) bool {
	if r.text("type") != "manual" {
		return false
	}
	status := r.integer("manual_status")
	return r.null("manual_status") || (status != kumaUp && status != kumaDown)
}
