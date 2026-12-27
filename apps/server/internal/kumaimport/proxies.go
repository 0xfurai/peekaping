package kumaimport

import (
	"net"
	"strconv"
	"strings"
	"unicode/utf8"

	"peekaping/internal/modules/workspaceport"
)

// maxProxyText is what the columns of Peekaping hold of a host, a user name and a password
const maxProxyText = 255

// proxies maps the proxy table. The monitors link to a proxy by its row's id as ref. Kuma's
// default flag only preselects the proxy in its form for a new monitor, so it says nothing here.
func (c *converter) proxies() []workspaceport.Proxy {
	proxies := []workspaceport.Proxy{}
	users := c.proxyUsers()
	for _, r := range c.data.rows("proxy") {
		about := c.about(workspaceport.RecordProxy, r.ref(), proxyAddress(r))
		switch {
		case !r.flag("active"):
			// Kuma's monitors go directly while their proxy is off, as they will without it
			about.dropped("active", "false")
		case proxyRefusal(r) != "":
			c.note(workspaceport.Change{
				Kind: NoteSkippedInvalid, Record: about.record, Ref: about.ref, Name: about.name,
				Reason: proxyRefusal(r), Monitors: users[r.ref()],
			})
		default:
			proxies = append(proxies, proxyOf(r))
		}
	}
	return proxies
}

// proxyAddress names a proxy in a note, as an import of Peekaping does. A host that holds
// credentials names nothing.
func proxyAddress(r row) string {
	host := strings.TrimSpace(r.text("host"))
	if host == "" || strings.Contains(host, "@") {
		return ""
	}
	if r.integer("port") == 0 {
		return host
	}
	return r.text("protocol") + "://" + net.JoinHostPort(host, strconv.Itoa(r.integer("port")))
}

// proxyRefusal is why a proxy that would pass the server's check still can't come over, or ""
func proxyRefusal(r row) string {
	switch {
	case r.text("protocol") == "socks4":
		return "Peekaping speaks SOCKS5 to every SOCKS proxy, and this one is SOCKS4"
	case strings.Contains(r.text("host"), "@"):
		return "its address holds a user name or password"
	case max(utf8.RuneCountInString(r.text("host")), utf8.RuneCountInString(r.text("username")), utf8.RuneCountInString(r.text("password"))) > maxProxyText:
		return "its host, user name or password is longer than " + strconv.Itoa(maxProxyText) + " characters"
	}
	return ""
}

// proxyUsers are the monitors that go through each proxy in Kuma, which only its HTTP types do
func (c *converter) proxyUsers() map[string][]string {
	users := map[string][]string{}
	for _, r := range c.data.rows("monitor") {
		switch r.text("type") {
		case "http", "keyword", "json-query":
			users[r.text("proxy_id")] = append(users[r.text("proxy_id")], c.names[r.ref()])
		}
	}
	return users
}

// proxyOf maps the row. Kuma sends the credentials only with auth on, and none when it has neither.
func proxyOf(r row) workspaceport.Proxy {
	p := workspaceport.Proxy{
		Ref: r.ref(), Protocol: r.text("protocol"), Host: strings.TrimSpace(r.text("host")), Port: r.integer("port"),
		SensitiveFields: []string{},
	}
	username, password := r.text("username"), r.text("password")
	if !r.flag("auth") || username == "" && password == "" {
		return p
	}
	p.Auth, p.Username, p.Password = true, username, password
	if password != "" {
		p.SensitiveFields = []string{"password"}
	}
	return p
}
