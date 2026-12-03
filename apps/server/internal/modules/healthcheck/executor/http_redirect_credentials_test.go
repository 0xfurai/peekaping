package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// seenRequests records the headers each path of a server received, in order
type seenRequests struct {
	mu   sync.Mutex
	byAt map[string][]http.Header
}

func (s *seenRequests) record(path string, h http.Header) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byAt == nil {
		s.byAt = map[string][]http.Header{}
	}
	s.byAt[path] = append(s.byAt[path], h.Clone())
}

// last is the headers of the latest request to path; it fails the test when there was none
func (s *seenRequests) last(t *testing.T, path string) http.Header {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	hs := s.byAt[path]
	require.NotEmpty(t, hs, "no request reached %s", path)
	return hs[len(hs)-1]
}

// all is the headers of every request to path, in order
func (s *seenRequests) all(path string) []http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]http.Header(nil), s.byAt[path]...)
}

// redirectCredentials are the secrets and the headers of a monitor in these tests
const (
	secretAPIKey   = "key-secret-value"
	secretCookie   = "session=secret-cookie"
	allowedLang    = "uk"
	basicUser      = "basic-user"
	basicPassword  = "basic-password"
	oauthToken     = "oauth-token-value"
	monitorHeaders = `{"X-Api-Key":"` + secretAPIKey + `","Cookie":"` + secretCookie + `","Accept-Language":"` + allowedLang + `"}`
)

// secretsMonitor is an HTTP monitor of url with the given authentication, whose custom headers
// carry an API key and a cookie, and one allow-listed header
func secretsMonitor(t *testing.T, targetURL, authMethod string, extra map[string]any) *Monitor {
	t.Helper()
	cfg := map[string]any{
		"url":                  targetURL,
		"method":               "GET",
		"encoding":             "json",
		"accepted_statuscodes": []string{"2XX"},
		"authMethod":           authMethod,
		"headers":              monitorHeaders,
		"max_redirects":        5,
		"ignore_tls_errors":    true,
	}
	switch authMethod {
	case "basic":
		cfg["basic_auth_user"] = basicUser
		cfg["basic_auth_pass"] = basicPassword
	case "ntlm":
		cfg["basic_auth_user"] = basicUser
		cfg["basic_auth_pass"] = basicPassword
		cfg["authDomain"] = "DOMAIN"
		cfg["authWorkstation"] = "WS"
	}
	for k, v := range extra {
		cfg[k] = v
	}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	return &Monitor{ID: "m", Type: "http", Name: "redirect secrets", Interval: 30, Timeout: 5, Config: string(raw)}
}

// oauthTokenServer answers every request with an access token
func oauthTokenServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":%q}`, oauthToken)
	}))
	t.Cleanup(server.Close)
	return server
}

// asLocalhost is the same server's address under the name localhost, which is another host than
// 127.0.0.1 that httptest listens on
func asLocalhost(t *testing.T, serverURL string) string {
	t.Helper()
	u, err := url.Parse(serverURL)
	require.NoError(t, err)
	u.Host = "localhost:" + u.Port()
	return u.String()
}

// redirectsTo is a handler that records each request and, on path /start, redirects to target
func redirectsTo(seen *seenRequests, target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		seen.record(r.URL.Path, r.Header)
		if r.URL.Path == "/start" {
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

// recordingServer answers 200 and records the headers of each request
func recordingServer(t *testing.T, seen *seenRequests, tls bool) *httptest.Server {
	t.Helper()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.record(r.URL.Path, r.Header)
		w.WriteHeader(http.StatusOK)
	})
	var server *httptest.Server
	if tls {
		server = httptest.NewTLSServer(handler)
	} else {
		server = httptest.NewServer(handler)
	}
	t.Cleanup(server.Close)
	return server
}

func runCheck(t *testing.T, m *Monitor) *Result {
	t.Helper()
	return NewHTTPExecutor(zap.NewNop().Sugar()).Execute(context.Background(), m, nil)
}

// authMethodCases are the ways a monitor adds credentials to its request
var authMethodCases = []struct {
	name       string
	authMethod string
}{
	{"basic auth", "basic"},
	{"oauth2 bearer token", "oauth2-cc"},
	{"custom headers only", "none"},
}

func monitorFor(t *testing.T, authMethod, targetURL string) *Monitor {
	t.Helper()
	extra := map[string]any{}
	if authMethod == "oauth2-cc" {
		extra["oauth_token_url"] = oauthTokenServer(t).URL
		extra["oauth_client_id"] = "id"
		extra["oauth_client_secret"] = "secret"
		extra["oauth_auth_method"] = "client_secret_post"
	}
	return secretsMonitor(t, targetURL, authMethod, extra)
}

// assertNoSecrets fails when h carries any credential or custom header of the monitor
func assertNoSecrets(t *testing.T, h http.Header) {
	t.Helper()
	assert.Empty(t, h.Values("Authorization"), "Authorization")
	assert.Empty(t, h.Values("Cookie"), "Cookie")
	assert.Empty(t, h.Values("Proxy-Authorization"), "Proxy-Authorization")
	assert.Empty(t, h.Values("X-Api-Key"), "X-Api-Key")
}

func TestHTTPExecutor_Redirect_OtherHostGetsNoCredentialsOrCustomHeaders(t *testing.T) {
	for _, tc := range authMethodCases {
		t.Run(tc.name, func(t *testing.T) {
			var seen seenRequests
			target := recordingServer(t, &seen, false)
			origin := httptest.NewServer(redirectsTo(&seen, asLocalhost(t, target.URL)+"/final"))
			t.Cleanup(origin.Close)

			result := runCheck(t, monitorFor(t, tc.authMethod, origin.URL+"/start"))

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assertNoSecrets(t, seen.last(t, "/final"))
		})
	}
}

func TestHTTPExecutor_Redirect_OtherPortGetsNoCredentialsOrCustomHeaders(t *testing.T) {
	for _, tc := range authMethodCases {
		t.Run(tc.name, func(t *testing.T) {
			var seen seenRequests
			target := recordingServer(t, &seen, false)
			origin := httptest.NewServer(redirectsTo(&seen, target.URL+"/final"))
			t.Cleanup(origin.Close)

			result := runCheck(t, monitorFor(t, tc.authMethod, origin.URL+"/start"))

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assertNoSecrets(t, seen.last(t, "/final"))
		})
	}
}

// The plain server listens on another port than the TLS one, so the secrets also go for that
// reason: a redirect from https to http on the same host and port can't be made with two
// httptest servers. TestHTTPExecutor_RedirectPolicy_KeepOrDropByTheTargetOfTheRedirect covers the
// downgrade alone.
func TestHTTPExecutor_Redirect_TLSServerToPlainServerGetsNoCredentialsOrCustomHeaders(t *testing.T) {
	for _, tc := range authMethodCases {
		t.Run(tc.name, func(t *testing.T) {
			var seen seenRequests
			plain := recordingServer(t, &seen, false)
			origin := httptest.NewTLSServer(redirectsTo(&seen, plain.URL+"/final"))
			t.Cleanup(origin.Close)

			result := runCheck(t, monitorFor(t, tc.authMethod, origin.URL+"/start"))

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assert.NotEmpty(t, seen.last(t, "/start").Get("X-Api-Key"), "the first request carries the key")
			assertNoSecrets(t, seen.last(t, "/final"))
		})
	}
}

func TestHTTPExecutor_Redirect_SameHostKeepsCredentialsAndCustomHeaders(t *testing.T) {
	var seen seenRequests
	origin := httptest.NewServer(redirectsTo(&seen, "/final"))
	t.Cleanup(origin.Close)

	result := runCheck(t, monitorFor(t, "basic", origin.URL+"/start"))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	got := seen.last(t, "/final")
	user, pass, ok := (&http.Request{Header: got}).BasicAuth()
	assert.True(t, ok)
	assert.Equal(t, basicUser, user)
	assert.Equal(t, basicPassword, pass)
	assert.Equal(t, secretAPIKey, got.Get("X-Api-Key"))
	assert.Equal(t, secretCookie, got.Get("Cookie"))
}

func TestHTTPExecutor_Redirect_SameHostKeepsOAuthBearerToken(t *testing.T) {
	var seen seenRequests
	origin := httptest.NewServer(redirectsTo(&seen, "/final"))
	t.Cleanup(origin.Close)

	result := runCheck(t, monitorFor(t, "oauth2-cc", origin.URL+"/start"))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assert.Equal(t, "Bearer "+oauthToken, seen.last(t, "/final").Get("Authorization"))
}

func TestHTTPExecutor_Redirect_OtherHostStillGetsAllowListedHeaders(t *testing.T) {
	var seen seenRequests
	target := recordingServer(t, &seen, false)
	origin := httptest.NewServer(redirectsTo(&seen, asLocalhost(t, target.URL)+"/final"))
	t.Cleanup(origin.Close)

	result := runCheck(t, monitorFor(t, "basic", origin.URL+"/start"))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	got := seen.last(t, "/final")
	assert.Equal(t, allowedLang, got.Get("Accept-Language"))
	assert.True(t, strings.HasPrefix(got.Get("User-Agent"), "peekaping/"), got.Get("User-Agent"))
	assert.Equal(t, "*/*", got.Get("Accept"))
}

func TestHTTPExecutor_Redirect_SecretsStayDroppedWhenTheChainReturnsToTheFirstHost(t *testing.T) {
	var seen seenRequests
	// first host: / -> /start -> other host /hop -> back to the first host /final
	var first *httptest.Server
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.record("/hop", r.Header)
		http.Redirect(w, r, first.URL+"/final", http.StatusFound)
	}))
	t.Cleanup(other.Close)
	first = httptest.NewServer(redirectsTo(&seen, asLocalhost(t, other.URL)+"/hop"))
	t.Cleanup(first.Close)

	result := runCheck(t, monitorFor(t, "basic", first.URL+"/start"))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assert.NotEmpty(t, seen.last(t, "/start").Get("Authorization"))
	assertNoSecrets(t, seen.last(t, "/hop"))
	assertNoSecrets(t, seen.last(t, "/final"))
}

// redirectRequests builds the request a redirect from fromURL to toURL gives the policy, with the
// headers Go copied from the first request, and the chain before it
func redirectRequests(t *testing.T, fromURL, toURL string) (*http.Request, []*http.Request) {
	t.Helper()
	newReq := func(u string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, u, nil)
		require.NoError(t, err)
		r.Header.Set("Authorization", "Basic abc")
		r.Header.Set("X-Api-Key", secretAPIKey)
		r.Header.Set("Accept-Language", allowedLang)
		return r
	}
	return newReq(toURL), []*http.Request{newReq(fromURL)}
}

func TestHTTPExecutor_RedirectPolicy_KeepOrDropByTheTargetOfTheRedirect(t *testing.T) {
	cases := []struct {
		name     string
		from, to string
		keeps    bool
	}{
		{"same host and scheme", "https://example.com/a", "https://example.com/b", true},
		{"host name case differs", "https://Example.COM/a", "https://example.com/b", true},
		{"default ports spelled out", "https://example.com/a", "https://example.com:443/b", true},
		{"http to https on the default ports", "http://example.com/a", "https://example.com/b", true},
		{"http to https on the same port", "http://example.com:8080/a", "https://example.com:8080/b", true},
		{"https to http on the same host", "https://example.com/a", "http://example.com/b", false},
		{"https to http on the same port", "https://example.com:8080/a", "http://example.com:8080/b", false},
		{"Unicode host and the punycode host of it", "https://bücher.de/a", "https://xn--bcher-kva.de/b", true},
		{"punycode host and the Unicode host of it", "https://xn--bcher-kva.de/a", "https://bücher.de/b", true},
		{"Unicode host in upper case", "https://BÜCHER.de/a", "https://xn--bcher-kva.de/b", true},
		{"other Unicode host", "https://bücher.de/a", "https://xn--bcher-kva.de.example/b", false},
		{"host with a trailing dot", "https://example.test/a", "https://example.test./b", false},
		{"other host", "https://example.com/a", "https://other.example.org/b", false},
		{"subdomain", "https://example.com/a", "https://api.example.com/b", false},
		{"other port", "https://example.com/a", "https://example.com:8443/b", false},
		{"http to https on other ports", "http://example.com:8080/a", "https://example.com:8443/b", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executor := NewHTTPExecutor(zap.NewNop().Sugar())
			req, via := redirectRequests(t, tc.from, tc.to)

			require.NoError(t, executor.redirectPolicy(5)(req, via))

			if tc.keeps {
				assert.Equal(t, "Basic abc", req.Header.Get("Authorization"))
				assert.Equal(t, secretAPIKey, req.Header.Get("X-Api-Key"))
				return
			}
			assertNoSecrets(t, req.Header)
			assert.Equal(t, allowedLang, req.Header.Get("Accept-Language"))
		})
	}
}

func TestHTTPExecutor_Redirect_SecretsStayDroppedAfterAHopBetweenTwoOtherHostRequests(t *testing.T) {
	var seen seenRequests
	// first host /start -> other host /hop -> other host /final: the last hop alone stays on one host
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.record(r.URL.Path, r.Header)
		if r.URL.Path == "/hop" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)
	first := httptest.NewServer(redirectsTo(&seen, asLocalhost(t, other.URL)+"/hop"))
	t.Cleanup(first.Close)

	result := runCheck(t, monitorFor(t, "basic", first.URL+"/start"))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assertNoSecrets(t, seen.last(t, "/hop"))
	assertNoSecrets(t, seen.last(t, "/final"))
}

func TestHTTPExecutor_Redirect_NTLMChallengeAfterAnotherHostGetsNoAuthorization(t *testing.T) {
	var seen seenRequests
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.record(r.URL.Path, r.Header)
		w.Header().Set("WWW-Authenticate", "NTLM")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(target.Close)
	origin := httptest.NewServer(redirectsTo(&seen, asLocalhost(t, target.URL)+"/final"))
	t.Cleanup(origin.Close)

	result := runCheck(t, monitorFor(t, "ntlm", origin.URL+"/start"))

	assert.Equal(t, shared.MonitorStatusDown, result.Status, "the challenge is not answered")
	reached := seen.all("/final")
	require.NotEmpty(t, reached, "the target is reached")
	for _, h := range reached {
		assertNoSecrets(t, h)
	}
}

func TestHTTPExecutor_RedirectPolicy_LogsTheDroppedHeaderNamesOnceWithoutValues(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	executor := NewHTTPExecutor(zap.New(core).Sugar())
	policy := executor.redirectPolicy(5)
	req, via := redirectRequests(t, "https://example.com/a", "https://other.example.org/b")
	req2, via2 := redirectRequests(t, "https://example.com/a", "https://third.example.org/c")

	require.NoError(t, policy(req, via))
	require.NoError(t, policy(req2, via2))

	entries := logs.FilterMessageSnippet("left the origin").All()
	require.Len(t, entries, 1)
	assert.Contains(t, entries[0].Message, "example.com")
	assert.Contains(t, entries[0].Message, "Authorization, X-Api-Key")
	assert.NotContains(t, entries[0].Message, secretAPIKey)
	assert.NotContains(t, entries[0].Message, "Basic abc")
}
