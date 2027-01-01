package kumaimport

import (
	"strconv"
	"strings"
)

// browserConfig is the config of a browser monitor. Kuma takes any page that ends with a 2XX or 3XX.
// Peekaping's browser is a setting of the install (BROWSER_URL), so the one the monitor names in
// Kuma stays behind, as does the wait before its screenshot.
func browserConfig(b *monitorBuild) {
	b.config["url"] = strings.TrimSpace(b.r.text("url"))
	b.config["accepted_statuscodes"] = []string{"2XX", "3XX"}
	b.config["keyword"] = ""
	b.config["ignore_tls_errors"] = false
	if b.r.integer("remote_browser") != 0 {
		b.dropped("remote_browser", "")
	}
	if delay := b.r.integer("screenshot_delay"); delay != 0 {
		b.dropped("screenshot_delay", strconv.Itoa(delay))
	}
}
