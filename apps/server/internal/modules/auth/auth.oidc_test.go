package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"peekaping/internal/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// discoverWith discovers a provider that is served over https, with a token endpoint as given
func discoverWith(t *testing.T, tokenEndpoint func(issuer string) string) error {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": server.URL, "authorization_endpoint": server.URL + "/authorize",
			"token_endpoint": tokenEndpoint(server.URL), "jwks_uri": server.URL + "/keys",
		})
	}))
	t.Cleanup(server.Close)
	client := NewOIDCClient(&config.Config{OIDCIssuerURL: server.URL, OIDCClientID: "id", OIDCClientSecret: "secret"}, nil, nil, zap.NewNop().Sugar())
	client.http.Transport = server.Client().Transport
	_, err := client.discover()
	return err
}

func TestOIDCClient_AnHTTPSProviderMustKeepToHTTPS(t *testing.T) {
	require.NoError(t, discoverWith(t, func(issuer string) string { return issuer + "/token" }))
	assert.ErrorIs(t, discoverWith(t, func(issuer string) string {
		return strings.Replace(issuer, "https://", "http://", 1) + "/token"
	}), ErrSSOUnavailable)
}

func TestOIDCClient_RefusesARedirectFromHTTPSToHTTP(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the http address was called") }))
	t.Cleanup(plain.Close)
	server := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusTemporaryRedirect))
	t.Cleanup(server.Close)
	client := NewOIDCClient(&config.Config{}, nil, nil, zap.NewNop().Sugar())
	client.http.Transport = server.Client().Transport

	res, err := client.http.Post(server.URL, "text/plain", strings.NewReader("secret"))
	if res != nil {
		_ = res.Body.Close()
	}

	assert.ErrorContains(t, err, "from https to http")
}
