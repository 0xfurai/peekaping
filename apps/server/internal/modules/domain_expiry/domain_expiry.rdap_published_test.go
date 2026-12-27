package domain_expiry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Answers that others published, shortened to what matters here: Verisign's for oracle.com, from
// https://www.example-code.com/js/RDAP_domain_lookup.asp, and the domain a registry answers in RFC
// 9083 section 5.3 (figure 24), whose nested objects have events of their own. They are found through
// a list shaped as the example of RFC 9224 section 4.
func TestRDAP_ReadsPublishedAnswers(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := map[string]string{
			"/myrdap/domain/oracle.com":                          "testdata/verisign_oracle.com.json",
			"/rdap/xn--fo-5ja.example/domain/xn--fo-5ja.example": "testdata/rfc9083_domain.json",
		}[r.URL.Path]
		if r.URL.Path == "/dns.json" {
			_, _ = fmt.Fprintf(w, `{
				"version": "1.0",
				"publication": "2024-01-07T10:11:12Z",
				"description": "Some text",
				"services": [
					[["net", "com"], ["%[1]s/myrdap/"]],
					[["org", "mytld"], ["%[1]s/org/"]],
					[["example"], ["%[1]s/rdap/xn--fo-5ja.example/"]]
				]
			}`, server.URL)
			return
		}
		body, err := os.ReadFile(file)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/rdap+json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	client := NewRDAP(server.URL + "/dns.json")

	for domain, want := range map[string]time.Time{
		"oracle.com":         time.Date(2025, 12, 1, 5, 0, 0, 0, time.UTC),
		"xn--fo-5ja.example": time.Date(2016, 12, 31, 23, 59, 59, 0, time.UTC),
	} {
		got, err := client.ExpiresAt(context.Background(), domain)
		require.NoError(t, err, domain)
		assert.Equal(t, want, got, domain)
	}
}

// RFC 9224 section 3 has the client prefer the secure URL, wherever it is in the list
func TestRDAP_PrefersTheSecureServer(t *testing.T) {
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"services":[[["xn--zckzah"],["http://example.net/rdap/xn--zckzah/","https://example.net/rdap/xn--zckzah/"]]]}`))
	}))
	t.Cleanup(list.Close)

	server, err := NewRDAP(list.URL).serverOf(context.Background(), "example.xn--zckzah")

	require.NoError(t, err)
	assert.Equal(t, "https://example.net/rdap/xn--zckzah/", server)
}
