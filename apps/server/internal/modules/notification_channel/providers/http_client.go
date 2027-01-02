package providers

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"peekaping/internal/netguard"

	"golang.org/x/net/idna"
)

// httpClientTimeout bounds each request a provider makes, so an endpoint that never
// answers can't hold up a notification
const httpClientTimeout = 10 * time.Second

// NewHTTPClient returns the client providers send with. One client is shared by all
// providers, so they reuse connections.
func NewHTTPClient() *http.Client {
	return NewGuardedHTTPClient(nil)
}

// NewGuardedHTTPClient is NewHTTPClient for a client that dials through the guard while it is on
// (BLOCK_PRIVATE_TARGETS, PP-158). The guard checks the address each connection is made to, after the
// name is resolved, so a URL that is a blocked address, a name that resolves to one and a redirect to
// one are all refused. A request that goes through a proxy from the server's environment
// (HTTPS_PROXY, HTTP_PROXY) dials the proxy, which is the install's own, unchecked, and its target is
// checked before it is sent (see guardedTransport). A guard that is off, or nil, leaves the client as
// NewHTTPClient makes it, with the default transport.
func NewGuardedHTTPClient(guard *netguard.Guard) *http.Client {
	client := &http.Client{
		Timeout:       httpClientTimeout,
		CheckRedirect: rejectHTTPSDowngrade,
	}
	if guard.Enabled() {
		var base *http.Transport
		if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
			base = defaultTransport.Clone()
		} else {
			// Something replaced the default transport, as a test does
			base = &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
		}
		// The direct transport's dialer is the default transport's, with the guard's check added
		direct := base.Clone()
		direct.Proxy = nil
		direct.DialContext = guard.Dialer(&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		client.Transport = &guardedTransport{guard: guard, proxy: base.Proxy, direct: direct, proxied: base}
	}
	return client
}

// WithoutTLSVerify returns a client that sends as client does, through the same guard and with the
// same redirect rule, but doesn't verify the certificate of the server it sends to: for a
// self-hosted endpoint whose certificate is self-signed or signed by a private CA. Its transport is
// a copy of client's, so it shares no connections with client: make it once and keep it.
func WithoutTLSVerify(client *http.Client) *http.Client {
	insecure := *client
	insecure.Transport = transportWithoutTLSVerify(client.Transport)
	return &insecure
}

// transportWithoutTLSVerify copies a client's transport with certificate verification off. A
// transport it doesn't know is kept as it is, so it goes on verifying.
func transportWithoutTLSVerify(rt http.RoundTripper) http.RoundTripper {
	switch t := rt.(type) {
	case nil:
		// The client sends with the default transport
		if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
			return cloneWithoutTLSVerify(defaultTransport)
		}
		// Something replaced the default transport, as a test does
		return cloneWithoutTLSVerify(&http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true})
	case *http.Transport:
		return cloneWithoutTLSVerify(t)
	case *guardedTransport:
		return &guardedTransport{guard: t.guard, proxy: t.proxy, direct: cloneWithoutTLSVerify(t.direct), proxied: cloneWithoutTLSVerify(t.proxied)}
	default:
		return rt
	}
}

// cloneWithoutTLSVerify copies a transport with verification off for the servers it sends to, and
// still on for an HTTPS proxy it sends through: a proxy is the installation's, and a man in the
// middle posing as it would get the CONNECT and the proxy's credentials. Go dials an HTTPS proxy
// with DialTLSContext, and does the TLS handshake with the server behind it with TLSClientConfig, so
// TLSClientConfig skips verification, and DialTLSContext verifies an address the transport picked
// as an HTTPS proxy and skips verification for any other (a server it reaches directly).
func cloneWithoutTLSVerify(t *http.Transport) *http.Transport {
	clone := t.Clone()
	verifying := &tls.Config{}
	if clone.TLSClientConfig != nil {
		verifying = clone.TLSClientConfig.Clone()
	}
	insecure := verifying.Clone()
	insecure.InsecureSkipVerify = true
	// The CONNECT sent to a proxy is HTTP/1.1, so the handshake with it offers no other protocol,
	// as Go's own transport does: a proxy that picked h2 couldn't read the CONNECT
	proxyConfig := verifying.Clone()
	proxyConfig.NextProtos = nil
	clone.TLSClientConfig = insecure
	if clone.Proxy == nil {
		return clone
	}

	var httpsProxies sync.Map // the addresses of the HTTPS proxies the transport picked
	pickProxy := clone.Proxy
	clone.Proxy = func(req *http.Request) (*url.URL, error) {
		proxyURL, err := pickProxy(req)
		if err == nil && proxyURL != nil && proxyURL.Scheme == "https" {
			httpsProxies.Store(httpsProxyAddr(proxyURL), struct{}{})
		}
		return proxyURL, err
	}
	dial := clone.DialContext
	if dial == nil {
		dial = (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	}
	clone.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		config := insecure
		if _, isProxy := httpsProxies.Load(addr); isProxy {
			config = proxyConfig
		}
		return dialTLS(ctx, dial, network, addr, config, clone.TLSHandshakeTimeout)
	}
	return clone
}

// httpsProxyAddr is the address the transport dials for an HTTPS proxy: its host, in the ASCII form
// Go dials a Unicode name in, and its port, 443 when the URL gives none
func httpsProxyAddr(proxyURL *url.URL) string {
	host := proxyURL.Hostname()
	if ascii, err := idna.Lookup.ToASCII(host); err == nil {
		host = ascii
	}
	port := proxyURL.Port()
	if port == "" {
		port = "443"
	}
	return net.JoinHostPort(host, port)
}

// dialTLS dials addr and does a TLS handshake with config, naming the host as the server when
// config names none. net/http doesn't bound a handshake it leaves to DialTLSContext, so the
// handshake is held to the transport's TLSHandshakeTimeout here, when it has one.
func dialTLS(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), network, addr string, config *tls.Config, handshakeTimeout time.Duration) (net.Conn, error) {
	raw, err := dial(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	config = config.Clone()
	if config.ServerName == "" {
		if host, _, err := net.SplitHostPort(addr); err == nil {
			config.ServerName = host
		}
	}
	handshakeCtx := ctx
	if handshakeTimeout > 0 {
		var cancel context.CancelFunc
		handshakeCtx, cancel = context.WithTimeout(ctx, handshakeTimeout)
		defer cancel()
	}
	conn := tls.Client(raw, config)
	if err := conn.HandshakeContext(handshakeCtx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	return conn, nil
}

// guardedTransport sends a request straight to its host through the guard's dialer, or through
// the proxy that the server's environment names for it. The proxy is dialed as the default
// transport does: the guard would check the proxy's address, not the target's. So the target is
// checked before the request goes to the proxy instead, each address its name resolves to: the
// proxy resolves the name itself, and may use any of them. The client sends each redirect through
// RoundTrip again, so a redirect to a blocked address is refused as well.
type guardedTransport struct {
	guard *netguard.Guard
	// proxy picks the proxy for a request, nil for none: http.ProxyFromEnvironment
	proxy   func(*http.Request) (*url.URL, error)
	direct  *http.Transport
	proxied *http.Transport
}

func (t *guardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var proxyURL *url.URL
	if t.proxy != nil {
		var err error
		if proxyURL, err = t.proxy(req); err != nil {
			closeRequestBody(req)
			return nil, err
		}
	}
	if proxyURL == nil {
		return t.direct.RoundTrip(req)
	}
	if err := t.checkTarget(req.Context(), req.URL.Hostname()); err != nil {
		closeRequestBody(req)
		return nil, err
	}
	return t.proxied.RoundTrip(req)
}

// checkTarget refuses a host that is a blocked address, or a name any of whose addresses is
// blocked
func (t *guardedTransport) checkTarget(ctx context.Context, host string) error {
	if err := t.guard.CheckLiteral(host); err != nil {
		return fmt.Errorf("%w: %s", netguard.ErrBlocked, host)
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return err
	}
	for _, addr := range addrs {
		if t.guard.CheckLiteral(addr.Unmap().String()) != nil {
			return fmt.Errorf("%w: %s", netguard.ErrBlocked, addr.Unmap())
		}
	}
	return nil
}

// closeRequestBody closes the body of a request that a RoundTrip doesn't send, as RoundTrip must
func closeRequestBody(req *http.Request) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
}

// rejectHTTPSDowngrade stops redirects from HTTPS to HTTP. net/http keeps the
// Authorization header on same-host redirects, so a token would go out in cleartext.
// It fails the request rather than returning the redirect, which providers that only
// check for 4xx and 5xx statuses would count as sent.
func rejectHTTPSDowngrade(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("refused a %s redirect from HTTPS to HTTP", req.Response.Status)
	}
	return nil
}
