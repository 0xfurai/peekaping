package domain_expiry

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"

	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/shared"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// watchedTypes are the monitor types whose target is usually a public name. The setting does
// nothing on another type. The web app lists the same ones (domain-expiry-support.ts).
var watchedTypes = []string{"http", "http-keyword", "http-json-query", "tcp", "ping", "dns", "grpc-keyword", "smtp", "mqtt", "websocket", "browser"}

// domainOf returns the registered domain of the monitor's target, or "" when it has none
func domainOf(registry *executor.ExecutorRegistry, m *shared.Monitor) string {
	if !slices.Contains(watchedTypes, m.Type) {
		return ""
	}
	if m.Type == "dns" {
		// The host a DNS check dials is its resolver. The name it asks for is the target.
		var cfg struct {
			Host string `json:"host"`
		}
		if json.Unmarshal([]byte(m.Config), &cfg) != nil {
			return ""
		}
		return registeredDomain(cfg.Host)
	}
	// The target comes before the other hosts a check dials, such as an OAuth token server
	hosts := registry.Targets(m.Type, m.Config)
	if len(hosts) == 0 {
		return ""
	}
	return registeredDomain(hosts[0])
}

// registeredDomain returns the domain someone registered for host: example.co.uk for
// shop.example.co.uk. It is "" for an IP address and for a name that isn't under a public suffix
// with a label of its own, such as localhost.
//
// Only the suffixes registries run count. The list of public suffixes also has private ones, such as
// github.io: the domain that expires under those is the suffix's own, github.io.
func registeredDomain(host string) string {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if _, err := netip.ParseAddr(host); err == nil {
		return ""
	}
	host, err := idna.Lookup.ToASCII(host)
	if err != nil || host == "" {
		return ""
	}

	suffix, icann := publicsuffix.PublicSuffix(host)
	for !icann {
		_, parent, found := strings.Cut(suffix, ".")
		if !found {
			break
		}
		suffix, icann = publicsuffix.PublicSuffix(parent)
	}
	name := strings.TrimSuffix(host, "."+suffix)
	if name == host || name == "" {
		return ""
	}
	return name[strings.LastIndex(name, ".")+1:] + "." + suffix
}
