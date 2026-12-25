package providers

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"peekaping/internal/netguard"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewHTTPClient_RefusesRedirectFromHTTPSToHTTP(t *testing.T) {
	var plainHit atomic.Bool
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plainHit.Store(true)
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/hook", http.StatusTemporaryRedirect)
	}))
	defer secure.Close()
	client := NewHTTPClient()
	client.Transport = secure.Client().Transport

	resp, err := client.Post(secure.URL+"/hook", "application/json", nil)

	// An error, not the 3xx response: providers that only check for 4xx and 5xx would
	// report the redirect as sent
	if resp != nil {
		resp.Body.Close()
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "307 Temporary Redirect")
	assert.False(t, plainHit.Load(), "credentials must not follow a redirect to plain HTTP")
}

// With the guard on, a proxy from the server's environment (HTTP_PROXY, HTTPS_PROXY) is the
// install's own, so it is dialed even on a private address. What it would dial is checked before
// the request goes to it: a target at a blocked address, or a redirect to one, never reaches the
// proxy. Go reads the proxy variables once per process, so the test runs itself again with a proxy
// set, the way the standard library's own tests do.
func TestNewGuardedHTTPClient_SendsThroughAnEnvironmentProxyAndChecksTheTargetFirst(t *testing.T) {
	if os.Getenv("PEEKAPING_TEST_CHANNEL_PROXY") != "" {
		client := NewGuardedHTTPClient(netguard.New(true))

		resp, err := client.Get("http://203.0.113.10/hook")
		require.NoError(t, err, "the proxy is on loopback, which the guard blocks for a direct request")
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "via proxy", string(body))

		for _, url := range []string{"http://169.254.169.254/latest/meta-data", "http://203.0.113.10/redirect"} {
			resp, err := client.Get(url)
			if resp != nil {
				resp.Body.Close()
			}
			require.Error(t, err, url)
			assert.Contains(t, err.Error(), "target address is not allowed", url)
		}
		return
	}

	var mu sync.Mutex
	var seen []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.String())
		mu.Unlock()
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "http://10.0.0.1/inside", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "via proxy")
	}))
	defer proxy.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNewGuardedHTTPClient_SendsThroughAnEnvironmentProxyAndChecksTheTargetFirst$", "-test.v")
	cmd.Env = append(os.Environ(), "PEEKAPING_TEST_CHANNEL_PROXY=1",
		"HTTP_PROXY="+proxy.URL, "http_proxy="+proxy.URL, "NO_PROXY=", "no_proxy=")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	// A renamed test would match nothing and exit 0.
	require.Contains(t, string(out), "--- PASS: TestNewGuardedHTTPClient_SendsThroughAnEnvironmentProxyAndChecksTheTargetFirst", string(out))
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"http://203.0.113.10/hook", "http://203.0.113.10/redirect"}, seen, "the blocked targets never reached the proxy")
}

// WithoutTLSVerify turns certificate verification off on a copy of the client: the client itself
// still verifies, and the copy keeps its timeout, its redirect rule and its guard
func TestWithoutTLSVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()

	for name, client := range map[string]*http.Client{
		"the default transport":  NewHTTPClient(),
		"a guarded transport":    NewGuardedHTTPClient(netguard.NewWithPrefixes(netip.MustParsePrefix("169.254.0.0/16"))),
		"a transport of its own": {Transport: &http.Transport{}},
	} {
		t.Run(name, func(t *testing.T) {
			insecure := WithoutTLSVerify(client)

			resp, err := insecure.Get(server.URL)
			require.NoError(t, err)
			_ = resp.Body.Close()

			_, err = client.Get(server.URL)
			require.Error(t, err, "the client it was copied from still verifies")
			assert.ErrorContains(t, err, "certificate")

			assert.Equal(t, client.Timeout, insecure.Timeout)
			assert.Equal(t, client.CheckRedirect == nil, insecure.CheckRedirect == nil)
		})
	}
}

// A transport WithoutTLSVerify doesn't know is kept as it is, so the client goes on verifying
func TestWithoutTLSVerify_KeepsATransportItDoesntKnow(t *testing.T) {
	unknown := roundTripperFunc(func(*http.Request) (*http.Response, error) { return nil, io.EOF })
	insecure := WithoutTLSVerify(&http.Client{Transport: unknown})

	_, isFunc := insecure.Transport.(roundTripperFunc)
	assert.True(t, isFunc)
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// connectProxy is an HTTPS proxy with a self-signed certificate that tunnels CONNECT requests. It
// counts the CONNECTs it gets.
func connectProxy(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var connects atomic.Int32
	proxy := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT only", http.StatusMethodNotAllowed)
			return
		}
		connects.Add(1)
		target, err := net.Dial("tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		client, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			_ = target.Close()
			return
		}
		_, _ = buf.WriteString("HTTP/1.1 200 Connection established\r\n\r\n")
		_ = buf.Flush()
		go func() { _, _ = io.Copy(target, buf); _ = target.Close() }()
		_, _ = io.Copy(client, target)
		_ = client.Close()
	}))
	t.Cleanup(proxy.Close)
	return proxy, &connects
}

// Skipping verification is for the server sent to, not for the HTTPS proxy sent through: a proxy
// whose certificate isn't trusted is refused before it gets the CONNECT
func TestWithoutTLSVerify_StillVerifiesAnHTTPSProxy(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	proxy, connects := connectProxy(t)
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(t, err)

	insecure := WithoutTLSVerify(&http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}})
	_, err = insecure.Get(server.URL)

	require.Error(t, err)
	assert.ErrorContains(t, err, "certificate")
	assert.Zero(t, connects.Load(), "the untrusted proxy got no CONNECT")
}

// selfSignedServer is an HTTPS server on loopback with a self-signed certificate of its own, not the
// one every httptest TLS server shares
func selfSignedServer(t *testing.T) *httptest.Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "self-signed ntfy"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

// Through an HTTPS proxy the client trusts, the client without verification reaches a server whose
// certificate it doesn't trust
func TestWithoutTLSVerify_ReachesASelfSignedServerThroughATrustedHTTPSProxy(t *testing.T) {
	server := selfSignedServer(t)
	proxy, connects := connectProxy(t)
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(t, err)
	trusted := x509.NewCertPool()
	trusted.AddCert(proxy.Certificate())

	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), TLSClientConfig: &tls.Config{RootCAs: trusted}}}
	_, err = client.Get(server.URL)
	require.Error(t, err, "the client itself still verifies the server")

	resp, err := WithoutTLSVerify(client).Get(server.URL)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, int32(2), connects.Load(), "both requests went through the proxy")
}
