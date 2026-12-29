package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"peekaping/internal/modules/shared"
	"peekaping/internal/netguard"
)

// browserBinaries are where a machine that runs the tests may have a Chromium, CI's among them
var browserBinaries = []string{"google-chrome", "chromium", "chromium-browser", "/opt/pw-browsers/chromium"}

// startBrowser starts a Chromium for the test and returns the address of its debugging port. With
// PEE_TEST_BROWSER_URL set, it returns that browser. The test is skipped on a machine without one.
func startBrowser(t *testing.T) string {
	t.Helper()
	if endpoint := os.Getenv("PEE_TEST_BROWSER_URL"); endpoint != "" {
		return endpoint
	}
	binary := ""
	for _, name := range browserBinaries {
		if found, err := exec.LookPath(name); err == nil {
			binary = found
			break
		}
	}
	if binary == "" {
		t.Skip("no Chromium on this machine")
	}
	profile, err := os.MkdirTemp("", "peekaping-browser")
	require.NoError(t, err)
	cmd := exec.Command(binary, "--headless", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
		"--remote-debugging-port=0", "--user-data-dir="+profile, "about:blank")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = os.RemoveAll(profile)
	})

	// Chromium writes the port it took to a file of its profile
	var port string
	require.Eventually(t, func() bool {
		written, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		port, _, _ = strings.Cut(string(written), "\n")
		return err == nil && port != ""
	}, 30*time.Second, 50*time.Millisecond, "Chromium did not start")
	return "http://127.0.0.1:" + port
}

func browserMonitor(t *testing.T, cfg BrowserConfig) *Monitor {
	t.Helper()
	if cfg.AcceptedStatusCodes == nil {
		cfg.AcceptedStatusCodes = []string{"2XX"}
	}
	config, err := json.Marshal(cfg)
	require.NoError(t, err)
	return &Monitor{ID: "browser", Name: "browser", Type: BrowserType, Interval: 60, Timeout: 20, Config: string(config)}
}

func newBrowserExecutor(endpoint string) *BrowserExecutor {
	return NewBrowserExecutor(zap.NewNop().Sugar(), BrowserSettings{URL: endpoint})
}

func TestBrowserExecutor_JudgesAPageInARealBrowser(t *testing.T) {
	endpoint := startBrowser(t)
	mux := http.NewServeMux()
	html := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><title>t</title><body>" + body))
		})
	}
	html("/plain", `<p>Hello "world"</p>`)
	html("/late", `<script>setTimeout(() => { document.body.append("Order " + "ready") }, 600)</script>`)
	html("/hidden", `<p style="display:none">Secret text</p>`)
	html("/hidden-body", `<style>body { display: none }</style><p>Secret text</p>`)
	html("/moves-on", `<script>setTimeout(() => { location.href = "/missing" }, 600)</script>`)
	html("/moves-on-well", `<script>setTimeout(() => { location.href = "/plain" }, 600)</script>`)
	html("/moves-to-another-host", `<script>setTimeout(() => { location.href = "http://localhost:" + location.port + "/missing" }, 600)</script>`)
	html("/moves-on-to-a-hang", `<script>setTimeout(() => { location.href = "/hangs" }, 300)</script>`)
	html("/downloads", `<script>setTimeout(() => { location.href = "/download"; setTimeout(() => document.body.append("Your file"), 600) }, 300)</script>`)
	html("/alert", `<script>alert("stop")</script><p>After the alert</p>`)
	html("/script-redirect", `<script>location.replace("/missing")</script>`)
	html("/frame", `<p>Outside</p><iframe src="/missing"></iframe>`)
	html("/hangs", `<img src="/never">`)
	html("/cookie", `<script>document.body.append(document.cookie ? "seen before" : "first visit"); document.cookie = "a=1"</script>`)
	mux.HandleFunc("/missing", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<!doctype html><body>Nothing here"))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/plain", http.StatusFound) })
	mux.HandleFunc("/download", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Disposition", "attachment; filename=a.bin")
		_, _ = w.Write([]byte("data"))
	})
	mux.HandleFunc("/never", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	site := httptest.NewServer(mux)
	t.Cleanup(site.Close)
	secure := httptest.NewTLSServer(mux)
	t.Cleanup(secure.Close)
	sitePorts := map[string]bool{}
	for _, address := range []string{site.URL, secure.URL} {
		at, err := url.Parse(address)
		require.NoError(t, err)
		sitePorts[at.Port()] = true
	}
	executor := newBrowserExecutor(endpoint)

	for _, tc := range []struct {
		name    string
		cfg     BrowserConfig
		timeout int
		up      bool
		message string
	}{
		{name: "a page", cfg: BrowserConfig{Url: site.URL + "/plain"}, up: true, message: "200 - page loaded"},
		{name: "text on the page", cfg: BrowserConfig{Url: site.URL + "/plain", Keyword: `Hello "world"`}, up: true, message: "200"},
		{name: "text a script adds after the load", cfg: BrowserConfig{Url: site.URL + "/late", Keyword: "Order ready"}, up: true, message: "200"},
		{name: "text that never shows", cfg: BrowserConfig{Url: site.URL + "/plain", Keyword: "goodbye"}, timeout: 2, message: "the keyword did not appear"},
		{name: "text that is hidden", cfg: BrowserConfig{Url: site.URL + "/hidden", Keyword: "Secret text"}, timeout: 2, message: "the keyword did not appear"},
		{name: "text in a body that is hidden", cfg: BrowserConfig{Url: site.URL + "/hidden-body", Keyword: "Secret text"}, timeout: 2, message: "the keyword did not appear"},
		{name: "text on a failing page that a loaded one goes to", cfg: BrowserConfig{Url: site.URL + "/moves-on", Keyword: "Nothing here"}, message: "status: 404"},
		{name: "text on a failing page of another host", cfg: BrowserConfig{Url: site.URL + "/moves-to-another-host", Keyword: "Nothing here"}, message: "status: 404"},
		{name: "text on a good page that a loaded one goes to", cfg: BrowserConfig{Url: site.URL + "/moves-on-well", Keyword: "Hello"}, up: true, message: "200"},
		{name: "a loaded page that goes to one that never finishes", cfg: BrowserConfig{Url: site.URL + "/moves-on-to-a-hang", Keyword: "Nothing here"}, timeout: 2, message: "did not finish loading within 2s"},
		{name: "text on a page that starts a download", cfg: BrowserConfig{Url: site.URL + "/downloads", Keyword: "Your file"}, up: true, message: "200"},
		{name: "a page that opens an alert", cfg: BrowserConfig{Url: site.URL + "/alert", Keyword: "After the alert"}, up: true, message: "200"},
		{name: "a status that isn't accepted", cfg: BrowserConfig{Url: site.URL + "/missing"}, message: "status: 404"},
		{name: "a 404 that is accepted", cfg: BrowserConfig{Url: site.URL + "/missing", AcceptedStatusCodes: []string{"404"}}, up: true, message: "404"},
		{name: "a redirect of the server", cfg: BrowserConfig{Url: site.URL + "/redirect", Keyword: "Hello"}, up: true, message: "200"},
		{name: "a redirect of a script", cfg: BrowserConfig{Url: site.URL + "/script-redirect"}, message: "status: 404"},
		{name: "a frame that fails", cfg: BrowserConfig{Url: site.URL + "/frame"}, up: true, message: "200"},
		{name: "a page that never finishes", cfg: BrowserConfig{Url: site.URL + "/hangs"}, timeout: 2, message: "did not finish loading within 2s"},
		{name: "a download", cfg: BrowserConfig{Url: site.URL + "/download"}, message: "net::ERR_ABORTED"},
		{name: "nothing listening", cfg: BrowserConfig{Url: fmt.Sprintf("http://127.0.0.1:%d", closedPort(t))}, message: "net::ERR_CONNECTION_REFUSED"},
		{name: "a certificate nobody trusts", cfg: BrowserConfig{Url: secure.URL + "/plain"}, message: "net::ERR_CERT"},
		{name: "that certificate, ignored", cfg: BrowserConfig{Url: secure.URL + "/plain", IgnoreTlsErrors: true}, up: true, message: "200"},
		{name: "the certificate again, not ignored", cfg: BrowserConfig{Url: secure.URL + "/plain"}, message: "net::ERR_CERT"},
		{name: "a first visit", cfg: BrowserConfig{Url: site.URL + "/cookie", Keyword: "first visit"}, up: true, message: "200"},
		{name: "a second one, without the cookie of the first", cfg: BrowserConfig{Url: site.URL + "/cookie", Keyword: "first visit"}, up: true, message: "200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			monitor := browserMonitor(t, tc.cfg)
			if tc.timeout > 0 {
				monitor.Timeout = tc.timeout
			}

			result := executor.Execute(context.Background(), monitor, nil)

			want := shared.MonitorStatusDown
			if tc.up {
				want = shared.MonitorStatusUp
			}
			assert.Equal(t, want, result.Status, result.Message)
			assert.Contains(t, result.Message, tc.message)
			assert.False(t, result.EndTime.Before(result.StartTime))
		})
	}

	t.Run("no page is left behind", func(t *testing.T) {
		assert.Eventually(t, func() bool {
			resp, err := http.Get(endpoint + "/json/list")
			if err != nil {
				return false
			}
			defer func() { _ = resp.Body.Close() }()
			var pages []struct {
				URL string `json:"url"`
			}
			if json.NewDecoder(resp.Body).Decode(&pages) != nil {
				return false
			}
			for _, page := range pages {
				// By port, since one of the pages moves to another host name of the site
				if at, err := url.Parse(page.URL); err != nil || sitePorts[at.Port()] {
					return false
				}
			}
			return true
		}, 5*time.Second, 100*time.Millisecond)
	})
}

func TestBrowserExecutor_StopsWhenTheCheckIsCancelled(t *testing.T) {
	endpoint := startBrowser(t)
	loading := make(chan struct{}, 1)
	site := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		loading <- struct{}{}
		<-r.Context().Done()
	}))
	t.Cleanup(site.Close)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan *Result, 1)

	go func() {
		done <- newBrowserExecutor(endpoint).Execute(ctx, browserMonitor(t, BrowserConfig{Url: site.URL}), nil)
	}()
	select {
	case <-loading:
	case result := <-done:
		t.Fatalf("the check ended before the page was asked for: %s", result.Message)
	case <-time.After(30 * time.Second):
		t.Fatal("the browser did not ask for the page")
	}
	cancel()

	select {
	case result := <-done:
		assert.Equal(t, shared.MonitorStatusDown, result.Status)
	case <-time.After(5 * time.Second):
		t.Fatal("the check went on after it was cancelled")
	}
}

func TestBrowserExecutor_WithoutABrowser(t *testing.T) {
	notABrowser, _ := countingServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) })
	refuses, _ := countingServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	silent, _ := silentServer(t)
	for _, tc := range []struct{ name, endpoint, message string }{
		{"none set up", "", "set BROWSER_URL"},
		{"nothing listening", fmt.Sprintf("http://127.0.0.1:%d?token=hush", closedPort(t)), "could not open a page in the browser"},
		{"nothing listening for a WebSocket", fmt.Sprintf("ws://127.0.0.1:%d?token=hush", closedPort(t)), "could not open a page in the browser"},
		{"another server", notABrowser.URL + "?token=hush", "not a Chromium debugging port"},
		{"a wrong token", refuses.URL + "?token=hush", "401"},
		{"a wrong token for a WebSocket", "ws" + strings.TrimPrefix(refuses.URL, "http") + "?token=hush", "401"},
		{"one that never answers", "http://" + silent, "did not answer in time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			monitor := browserMonitor(t, BrowserConfig{Url: "https://example.com"})
			monitor.Timeout = 1

			result := newBrowserExecutor(tc.endpoint).Execute(context.Background(), monitor, nil)

			assert.Equal(t, shared.MonitorStatusDown, result.Status)
			assert.Contains(t, result.Message, tc.message)
			assert.NotContains(t, result.Message, "hush")
		})
	}
}

// The browser makes the connections, so a check can't be held to the block and doesn't run
func TestBrowserExecutor_DoesNotRunWhilePrivateTargetsAreBlocked(t *testing.T) {
	browser, requests := countingServer(t, nil)
	guard := netguard.New(false)
	registry := NewExecutorRegistry(zap.NewNop().Sugar(), WithGuard(guard), WithBrowser(BrowserSettings{URL: browser.URL}))
	e, ok := registry.GetExecutor(BrowserType)
	require.True(t, ok)
	monitor := browserMonitor(t, BrowserConfig{Url: "https://example.com"})
	require.NoError(t, registry.ValidateConfig(BrowserType, monitor.Config))
	guard.Set(true)

	requireBlocked(t, e.Execute(context.Background(), monitor, nil))

	assert.Zero(t, requests.Load(), "the browser saw no request")
	assert.ErrorIs(t, registry.ValidateConfig(BrowserType, monitor.Config), netguard.ErrBlocked)
}

func TestBrowserExecutor_Validate(t *testing.T) {
	executor := newBrowserExecutor("")
	for config, valid := range map[string]bool{
		`{"url":"https://example.com","accepted_statuscodes":["2XX"]}`:                                                 true,
		`{"url":"http://10.0.0.1:8080/a","accepted_statuscodes":["200","3XX"],"keyword":"a","ignore_tls_errors":true}`: true,
		`{"url":"file:///etc/passwd","accepted_statuscodes":["2XX"]}`:                                                  false,
		`{"url":"javascript:alert(1)","accepted_statuscodes":["2XX"]}`:                                                 false,
		`{"url":"https://","accepted_statuscodes":["2XX"]}`:                                                            false,
		`{"url":"","accepted_statuscodes":["2XX"]}`:                                                                    false,
		`{"url":"https://example.com","accepted_statuscodes":[]}`:                                                      false,
		`{"url":"https://example.com"}`:                                                                                false,
		`{"url":"https://example.com","accepted_statuscodes":["9XX"]}`:                                                 false,
		`{"url":"https://example.com","accepted_statuscodes":["2XX"],"other":1}`:                                       false,
	} {
		err := executor.Validate(config)
		assert.Equal(t, valid, err == nil, "%s: %v", config, err)
	}
	hosts, err := executor.Targets(`{"url":"https://shop.example.com:8443/a","accepted_statuscodes":["2XX"]}`)
	require.NoError(t, err)
	assert.Equal(t, []string{"shop.example.com"}, hosts)
}

func TestBrowserExecutor_HasOnlySoManySlots(t *testing.T) {
	executor := NewBrowserExecutor(zap.NewNop().Sugar(), BrowserSettings{Concurrency: 1})
	release, err := executor.WaitForSlot(context.Background())
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = executor.WaitForSlot(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	var second atomic.Bool
	done := make(chan error, 1)
	go func() {
		_, err := executor.WaitForSlot(context.Background())
		second.Store(true)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	assert.False(t, second.Load(), "the slot is taken")
	release()
	require.NoError(t, <-done)
}

func TestValidateBrowserSettings(t *testing.T) {
	for _, endpoint := range []string{"", "http://chromium:9222", "https://browser.example.com", "ws://127.0.0.1:3000?token=t", "wss://b.example.com/x"} {
		assert.NoError(t, ValidateBrowserSettings(BrowserSettings{URL: endpoint}), endpoint)
	}
	for _, endpoint := range []string{"chromium:9222", "ftp://hush:9222", "http://", "http://hush:port", "hush"} {
		err := ValidateBrowserSettings(BrowserSettings{URL: endpoint})
		require.Error(t, err, endpoint)
		assert.NotContains(t, err.Error(), "hush")
	}
	assert.Error(t, ValidateBrowserSettings(BrowserSettings{Concurrency: -1}))
	assert.False(t, errors.Is(ValidateBrowserSettings(BrowserSettings{Concurrency: -1}), netguard.ErrBlocked))
}
