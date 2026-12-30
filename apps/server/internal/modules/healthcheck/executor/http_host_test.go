package executor

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const virtualHost = "app.example.com"

// seenHosts records the Host each path of a server was asked for, by the latest request
type seenHosts struct {
	mu   sync.Mutex
	byAt map[string]string
}

func (s *seenHosts) record(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byAt == nil {
		s.byAt = map[string]string{}
	}
	s.byAt[r.URL.Path] = r.Host
}

func (s *seenHosts) at(t *testing.T, path string) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	host, reached := s.byAt[path]
	require.True(t, reached, "no request reached %s", path)
	return host
}

// hostServer records the Host of each request, answers /start with a redirect to the Location that
// location gives, and any other path with 200
func hostServer(t *testing.T, seen *seenHosts, location func() string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.record(r)
		if r.URL.Path == "/start" {
			// not http.Redirect, which rewrites a relative Location
			w.Header().Set("Location", location())
			w.WriteHeader(http.StatusFound)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// hostMonitor is a monitor of targetURL with these custom headers
func hostMonitor(t *testing.T, targetURL string, headers map[string]string, extra map[string]any) *Monitor {
	t.Helper()
	raw, err := json.Marshal(headers)
	require.NoError(t, err)
	config := map[string]any{"headers": string(raw)}
	for k, v := range extra {
		config[k] = v
	}
	return secretsMonitor(t, targetURL, "none", config)
}

func urlHost(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	require.NoError(t, err)
	return u.Host
}

func TestHTTPExecutor_Host_IsSentInPlaceOfTheURLsHost(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers map[string]string
		want    string // "" for the host of the URL
	}{
		{"canonical name", map[string]string{"Host": virtualHost}, virtualHost},
		{"lower case name", map[string]string{"host": virtualHost}, virtualHost},
		{"with a port", map[string]string{"Host": virtualHost + ":8443"}, virtualHost + ":8443"},
		{"spaces around it", map[string]string{"Host": " " + virtualHost + " "}, virtualHost},
		{"tabs around it", map[string]string{"Host": "\t" + virtualHost + "\t"}, virtualHost},
		{"only spaces", map[string]string{"Host": "  "}, ""},
		{"beside another header", map[string]string{"Host": virtualHost, "X-Key": "k"}, virtualHost},
		{"empty", map[string]string{"Host": ""}, ""},
		{"none", map[string]string{"X-Key": "k"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen seenHosts
			server := hostServer(t, &seen, nil)
			want := tc.want
			if want == "" {
				want = urlHost(t, server.URL)
			}

			result := runCheck(t, hostMonitor(t, server.URL+"/", tc.headers, nil))

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assert.Equal(t, want, seen.at(t, "/"))
		})
	}
}

func TestHTTPExecutor_Host_ThatCannotBeSentIsDown(t *testing.T) {
	for _, host := range []string{
		"app.example.com\r\nX-Injected: 1",
		"app.example.com\r\n",
		"\napp.example.com",
		"\r\n",
		"app example com",
		"bücher.example",
	} {
		t.Run(host, func(t *testing.T) {
			var seen seenHosts
			server := hostServer(t, &seen, nil)

			result := runCheck(t, hostMonitor(t, server.URL+"/", map[string]string{"Host": host}, nil))

			assert.Equal(t, shared.MonitorStatusDown, result.Status)
			assert.Contains(t, result.Message, "invalid Host header")
			assert.Empty(t, seen.byAt, "nothing is sent")
		})
	}
}

func TestHTTPExecutor_Host_SetTwiceIsDown(t *testing.T) {
	for _, other := range []string{"other.example.com", virtualHost, ""} {
		t.Run(other, func(t *testing.T) {
			var seen seenHosts
			server := hostServer(t, &seen, nil)
			monitor := hostMonitor(t, server.URL+"/", map[string]string{"Host": virtualHost, "host": other}, nil)

			result := runCheck(t, monitor)

			assert.Equal(t, shared.MonitorStatusDown, result.Status)
			assert.Contains(t, result.Message, "invalid Host header: it is set more than once")
			assert.Empty(t, seen.byAt, "nothing is sent")
		})
	}
}

func TestHTTPExecutor_Host_IsSentOverTLS(t *testing.T) {
	var seen seenHosts
	serverNames := make(chan string, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen.record(r)
		serverNames <- r.TLS.ServerName
	}))
	t.Cleanup(server.Close)

	result := runCheck(t, hostMonitor(t, server.URL+"/", map[string]string{"Host": virtualHost}, nil))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assert.Equal(t, virtualHost, seen.at(t, "/"))
	assert.Empty(t, <-serverNames, "SNI follows the URL, and an IP address has none")
}

// ntlmChallenge is the smallest challenge (type 2) message an NTLM client answers: its signature,
// type, empty target name, the flags for Unicode and NTLM, server challenge and empty target info
var ntlmChallenge = "NTLMSSP\x00" + "\x02\x00\x00\x00" + strings.Repeat("\x00", 8) + "\x01\x02\x00\x00" +
	"\x01\x23\x45\x67\x89\xab\xcd\xef" + strings.Repeat("\x00", 16)

func TestHTTPExecutor_Host_IsSentWithEveryRequestOfAnNTLMHandshake(t *testing.T) {
	var hosts, messages []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hosts = append(hosts, r.Host)
		message, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(r.Header.Get("Authorization"), "NTLM "))
		if err != nil || len(message) < 9 {
			messages = append(messages, "none")
			w.Header().Set("WWW-Authenticate", "NTLM")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if message[8] == 1 {
			messages = append(messages, "negotiate")
			w.Header().Set("WWW-Authenticate", "NTLM "+base64.StdEncoding.EncodeToString([]byte(ntlmChallenge)))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		messages = append(messages, "authenticate")
	}))
	t.Cleanup(server.Close)
	monitor := secretsMonitor(t, server.URL+"/", "ntlm", map[string]any{"headers": `{"Host":"` + virtualHost + `"}`})

	result := runCheck(t, monitor)

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assert.Equal(t, []string{"none", "negotiate", "authenticate"}, messages)
	assert.Equal(t, []string{virtualHost, virtualHost, virtualHost}, hosts)
}

func TestHTTPExecutor_Host_StaysOnARedirectWithinTheOrigin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		location func(origin string) string
	}{
		{"relative location", func(string) string { return "/final" }},
		{"absolute location", func(origin string) string { return origin + "/final" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen seenHosts
			var server *httptest.Server
			server = hostServer(t, &seen, func() string { return tc.location(server.URL) })

			result := runCheck(t, hostMonitor(t, server.URL+"/start", map[string]string{"Host": virtualHost}, nil))

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assert.Equal(t, virtualHost, seen.at(t, "/start"))
			assert.Equal(t, virtualHost, seen.at(t, "/final"))
		})
	}
}

func TestHTTPExecutor_Host_IsDroppedWhenARedirectLeavesTheOrigin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		location func(target string) string
	}{
		{"absolute location", func(target string) string { return "http://" + target + "/final" }},
		// Go counts it as relative, and would keep the Host
		{"location without a scheme", func(target string) string { return "//" + target + "/final" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen seenHosts
			target := urlHost(t, asLocalhost(t, hostServer(t, &seen, nil).URL))
			origin := hostServer(t, &seen, func() string { return tc.location(target) })

			result := runCheck(t, hostMonitor(t, origin.URL+"/start", map[string]string{"Host": virtualHost}, nil))

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assert.Equal(t, virtualHost, seen.at(t, "/start"))
			assert.Equal(t, target, seen.at(t, "/final"))
		})
	}
}

func TestHTTPExecutor_Host_StaysDroppedWhenTheChainReturnsToTheFirstHost(t *testing.T) {
	var seen seenHosts
	var first *httptest.Server
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, first.URL+"/final", http.StatusFound)
	}))
	t.Cleanup(other.Close)
	first = hostServer(t, &seen, func() string { return asLocalhost(t, other.URL) + "/hop" })

	result := runCheck(t, hostMonitor(t, first.URL+"/start", map[string]string{"Host": virtualHost}, nil))

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assert.Equal(t, urlHost(t, first.URL), seen.at(t, "/final"))
}

func TestHTTPExecutor_RedirectPolicy_KeepsTheHostFromHTTPToHTTPSOnTheDefaultPorts(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, want string
	}{
		{"default ports", "http://192.0.2.10/a", "https://192.0.2.10/b", virtualHost},
		{"other ports", "http://192.0.2.10:8080/a", "https://192.0.2.10:8443/b", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, via := redirectRequests(t, tc.from, tc.to)
			via[0].Host = virtualHost

			require.NoError(t, NewHTTPExecutor(zap.NewNop().Sugar()).redirectPolicy(5)(req, via))

			assert.Equal(t, tc.want, req.Host)
		})
	}
}

func TestHTTPExecutor_RedirectPolicy_LogsADroppedHost(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	req, via := redirectRequests(t, "https://example.com/a", "https://other.example.org/b")
	via[0].Host = virtualHost

	require.NoError(t, NewHTTPExecutor(zap.New(core).Sugar()).redirectPolicy(5)(req, via))

	entries := logs.FilterMessageSnippet("left the origin").All()
	require.Len(t, entries, 1)
	assert.Contains(t, entries[0].Message, "Authorization, Host, X-Api-Key")
}

// proxyRequestLine runs the monitor through an HTTP proxy, and returns the address the request line
// asked the proxy for
func proxyRequestLine(t *testing.T, monitor *Monitor) string {
	t.Helper()
	var line string
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		line = r.RequestURI
	}))
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(u.Port())
	require.NoError(t, err)

	result := NewHTTPExecutor(zap.NewNop().Sugar()).Execute(t.Context(), monitor,
		&Proxy{Protocol: "http", Host: u.Hostname(), Port: port})

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	return line
}

// An HTTP proxy connects to the address in the request line, so it must stay that of the URL
func TestHTTPExecutor_Host_DoesNotChangeWhereAnHTTPProxyConnects(t *testing.T) {
	for _, tc := range []struct{ name, url, line string }{
		{"path and query", "http://192.0.2.10:8080/a%2Fb?q=1", "http://192.0.2.10:8080/a%2Fb?q=1"},
		{"no path", "http://192.0.2.10", "http://192.0.2.10/"},
		{"Unicode host", "http://bücher.example/", "http://xn--bcher-kva.example/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.line, proxyRequestLine(t, hostMonitor(t, tc.url, map[string]string{"Host": virtualHost}, nil)))
		})
	}
}

// An mTLS monitor has a transport of its own
func TestHTTPExecutor_Host_DoesNotChangeWhereAnHTTPProxyConnectsWithMTLS(t *testing.T) {
	pki := generateTestCerts(t, time.Now().Add(24*time.Hour))
	monitor := hostMonitor(t, "http://192.0.2.10:8080/a", map[string]string{"Host": virtualHost}, map[string]any{
		"authMethod": "mtls",
		"tlsCert":    pki.clientCertPEM,
		"tlsKey":     pki.clientKeyPEM,
		"tlsCa":      pki.caPEM,
	})

	assert.Equal(t, "http://192.0.2.10:8080/a", proxyRequestLine(t, monitor))
}
