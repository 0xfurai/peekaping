package domain_expiry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"peekaping/internal/version"
)

const (
	requestTimeout = 15 * time.Second
	// serversFor is how long IANA's list of RDAP servers is kept before it is read again
	serversFor = 24 * time.Hour
	// maxResponse bounds what is read of an answer. IANA's list is well under 1 MiB.
	maxResponse = 4 << 20
)

// The lookups that end with an answer, which is that there is no date
var (
	errUnsupported = errors.New("the registry has no RDAP server")
	errNotFound    = errors.New("the registry doesn't know the domain")
	errNoDate      = errors.New("the registry doesn't publish an expiry date")
)

// Lookup finds out when a domain expires
type Lookup interface {
	ExpiresAt(ctx context.Context, domain string) (time.Time, error)
}

// RDAP looks domains up with the Registration Data Access Protocol, the successor of WHOIS (RFC
// 9082 and 9083). IANA lists the server of each top-level domain (RFC 9224).
type RDAP struct {
	bootstrapURL string
	client       *http.Client
	now          func() time.Time

	mu sync.Mutex
	// servers are the base URLs by top-level domain, as IANA last listed them, and readAgainAt is when
	// the list is due to be read again
	servers     map[string]string
	readAgainAt time.Time
}

// NewRDAP creates a client that finds the servers in the list at bootstrapURL. BLOCK_PRIVATE_TARGETS
// doesn't apply to it: the list is the install's own setting and names the servers, and a user only
// chooses the domain.
func NewRDAP(bootstrapURL string) *RDAP {
	return &RDAP{bootstrapURL: bootstrapURL, client: &http.Client{Timeout: requestTimeout}, now: time.Now}
}

// ExpiresAt asks the domain's registry when it expires
func (r *RDAP) ExpiresAt(ctx context.Context, domain string) (time.Time, error) {
	server, err := r.serverOf(ctx, domain)
	if err != nil {
		return time.Time{}, err
	}
	address, err := url.JoinPath(server, "domain", domain)
	if err != nil {
		return time.Time{}, fmt.Errorf("RDAP server %q: %w", server, err)
	}
	var answer struct {
		Events []struct {
			Action string `json:"eventAction"`
			Date   string `json:"eventDate"`
		} `json:"events"`
	}
	if err := r.get(ctx, address, &answer); err != nil {
		var status statusError
		if errors.As(err, &status) && status.code == http.StatusNotFound {
			return time.Time{}, errNotFound
		}
		return time.Time{}, err
	}
	for _, event := range answer.Events {
		if strings.EqualFold(event.Action, "expiration") {
			return parseDate(event.Date)
		}
	}
	return time.Time{}, errNoDate
}

// dateLayouts are how registries write a date. RFC 9083 asks for the first.
var dateLayouts = []string{time.RFC3339, "2006-01-02T15:04:05", time.DateTime, time.DateOnly}

func parseDate(date string) (time.Time, error) {
	for _, layout := range dateLayouts {
		if parsed, err := time.Parse(layout, strings.TrimSpace(date)); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("the registry's expiry date can't be read: %q", date)
}

// serverOf returns the base URL of the RDAP server for the domain: the one listed for its longest
// suffix. A list that can't be read again is used for as long as it takes, and tried again within the
// hour: a slow failure must not hold up every lookup.
func (r *RDAP) serverOf(ctx context.Context, domain string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.servers == nil || !r.now().Before(r.readAgainAt) {
		servers, err := r.readServers(ctx)
		if err != nil && r.servers == nil {
			return "", fmt.Errorf("read the list of RDAP servers: %w", err)
		}
		r.readAgainAt = r.now().Add(retryAfter)
		if err == nil {
			r.servers, r.readAgainAt = servers, r.now().Add(serversFor)
		}
	}

	_, suffix, _ := strings.Cut(domain, ".")
	for suffix != "" {
		if server, ok := r.servers[suffix]; ok {
			return server, nil
		}
		_, suffix, _ = strings.Cut(suffix, ".")
	}
	return "", errUnsupported
}

// readServers reads IANA's list. Each service is a list of top-level domains and a list of URLs.
func (r *RDAP) readServers(ctx context.Context) (map[string]string, error) {
	var list struct {
		Services [][][]string `json:"services"`
	}
	if err := r.get(ctx, r.bootstrapURL, &list); err != nil {
		return nil, err
	}
	servers := map[string]string{}
	for _, service := range list.Services {
		if len(service) != 2 || len(service[1]) == 0 {
			continue
		}
		server := service[1][0]
		for _, candidate := range service[1] {
			if strings.HasPrefix(candidate, "https://") {
				server = candidate
				break
			}
		}
		for _, tld := range service[0] {
			servers[strings.ToLower(tld)] = server
		}
	}
	if len(servers) == 0 {
		return nil, errors.New("the list has no servers")
	}
	return servers, nil
}

// statusError is an answer that isn't 200
type statusError struct {
	host string
	code int
}

func (e statusError) Error() string { return fmt.Sprintf("%s answered %d", e.host, e.code) }

func (r *RDAP) get(ctx context.Context, address string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "Peekaping/"+version.Version)
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return statusError{host: req.URL.Host, code: resp.StatusCode}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(into)
}
