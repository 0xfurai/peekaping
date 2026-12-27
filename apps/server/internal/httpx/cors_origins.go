package httpx

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// CORSOrigins is the set of origins whose pages may read the API's responses. It is the
// CORS_ORIGINS setting, parsed once at startup. The zero value and a nil *CORSOrigins allow
// no origin.
type CORSOrigins struct {
	// client is the origin of CLIENT_URL beside a list of others, for AllowsLocalOrListed
	client  string
	any     bool
	origins map[string]struct{}
}

var (
	errNotOrigin = errors.New("want an origin such as https://example.com, with no path, query or credentials")
	errNotWebURL = errors.New("want an http or https URL such as https://example.com")
)

// ParseCORSOrigins parses a comma-separated list of origins, such as
// "https://peek.example,http://localhost:8383". An unset or empty list is the origin of
// clientURL. "*" alone allows any origin. An entry that isn't an origin, or a "*" next to other
// entries, is an error that names it.
func ParseCORSOrigins(list, clientURL string) (*CORSOrigins, error) {
	var entries []string
	for _, entry := range strings.Split(list, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			entries = append(entries, entry)
		}
	}

	if len(entries) == 0 {
		origin, err := clientOrigin(clientURL)
		if err != nil {
			return nil, fmt.Errorf("invalid CLIENT_URL %q: %w", clientURL, err)
		}
		return &CORSOrigins{origins: map[string]struct{}{origin: {}}}, nil
	}

	origins := &CORSOrigins{origins: map[string]struct{}{}}
	// The list alone decides about CORS, so a CLIENT_URL that isn't a web URL is no error beside one
	if client, err := clientOrigin(clientURL); err == nil {
		origins.client = client
	}
	for _, entry := range entries {
		if entry == "*" {
			if len(entries) > 1 {
				return nil, fmt.Errorf("invalid CORS_ORIGINS entry %q: it allows any origin, so it can't be listed with others", entry)
			}
			origins.any = true
			continue
		}
		origin, err := parseOrigin(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid CORS_ORIGINS entry %q: %w", entry, err)
		}
		origins.origins[origin] = struct{}{}
	}
	return origins, nil
}

// parseOrigin normalizes a list entry: the scheme and host in lowercase, the port as given and a
// trailing slash dropped. That is the form a browser sends in the Origin header.
func parseOrigin(entry string) (string, error) {
	u, err := url.Parse(entry)
	if err != nil || u.Opaque != "" || u.User != nil || strings.ContainsAny(entry, "?#") ||
		(u.Path != "" && u.Path != "/") {
		return "", errNotOrigin
	}
	origin, ok := originOf(u)
	if !ok {
		return "", errNotOrigin
	}
	return origin, nil
}

// clientOrigin is the origin of CLIENT_URL, whatever path it has.
func clientOrigin(clientURL string) (string, error) {
	u, err := url.Parse(clientURL)
	if err != nil {
		return "", errNotWebURL
	}
	origin, ok := originOf(u)
	if !ok {
		return "", errNotWebURL
	}
	return origin, nil
}

// originOf is the origin of u as a browser sends it: the scheme and host in lowercase, and the
// port unless it is the scheme's default (80 for http, 443 for https), which a browser leaves out.
func originOf(u *url.URL) (origin string, ok bool) {
	scheme := strings.ToLower(u.Scheme)
	defaultPort, web := defaultPorts[scheme]
	host := originHost(u)
	port, validPort := originPort(u)
	if !web || host == "" || !validPort {
		return "", false
	}
	if port == "" || port == defaultPort {
		return scheme + "://" + host, true
	}
	return scheme + "://" + host + ":" + port, true
}

// defaultPorts are the schemes of an origin, with the port a browser leaves out for each
var defaultPorts = map[string]string{"http": "80", "https": "443"}

// originHost is the host of u in lowercase, an IPv6 address in brackets, or "" for none
func originHost(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") { // an IPv6 address
		host = "[" + host + "]"
	}
	return host
}

// originPort is the port of u without leading zeros, or "" for none. It is not ok for a colon with
// no port after it, and for a port that isn't from 1 to 65535.
func originPort(u *url.URL) (port string, ok bool) {
	if strings.HasSuffix(u.Host, ":") { // a colon with no port after it
		return "", false
	}
	port = u.Port()
	if port == "" {
		return "", true
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", false
	}
	return strconv.Itoa(n), true // 080 is 80
}

// AllowOrigin returns the Access-Control-Allow-Origin value for a request from origin, or ""
// when a page on origin may not read the response.
func (o *CORSOrigins) AllowOrigin(origin string) string {
	if o == nil {
		return ""
	}
	if o.any {
		return "*"
	}
	if _, ok := o.origins[origin]; ok {
		return origin
	}
	return ""
}

// listed reports whether the set is a list of origins, rather than any origin or none.
func (o *CORSOrigins) listed() bool {
	return o != nil && !o.any && len(o.origins) > 0
}

// localSuffixes end the names that public DNS doesn't serve, so no website can own one: mDNS
// (RFC 6762), home networks (RFC 8375), ICANN's private-use name, "localhost" and what routers use
var localSuffixes = []string{".localhost", ".local", ".home.arpa", ".internal", ".lan"}

// AllowsLocalOrListed is whether origin is in the set or CLIENT_URL's, or its host is one that no website can take:
// an IP address, a name without a dot, or a name under one of localSuffixes. It tells a page of the
// install, opened by a home network's address, from a website whose domain points at that address.
func (o *CORSOrigins) AllowsLocalOrListed(origin string) bool {
	if o.AllowOrigin(origin) != "" || o.isClient(origin) {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if _, web := originOf(u); !web {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range localSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// isClient is whether origin is CLIENT_URL's, where CORS_ORIGINS lists others
func (o *CORSOrigins) isClient(origin string) bool {
	return o != nil && o.client != "" && origin == o.client
}
