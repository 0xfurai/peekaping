package providers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"peekaping/internal/netguard"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Validation allows a priority of 1 to 5, but Send takes the config as it is: a priority that is
// left out is the default one, and one below it sends no priority
func TestNTFYSendPriorityOutsideValidation(t *testing.T) {
	cases := []struct {
		name         string
		priority     string
		wantPriority string
	}{
		{"left out", ``, "3"},
		{"zero", `, "priority": 0`, "3"},
		{"set", `, "priority": 5`, "5"},
		{"below one", `, "priority": -1`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var priority string
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				priority = r.Header.Get("X-Priority")
			}))
			defer endpoint.Close()

			config := `{"server_url": "` + endpoint.URL + `", "topic": "peekaping", "authentication_type": "none"` + tc.priority + `}`
			message, mon, hb := goldenNotification(downEvent)
			err := NewNTFYSender(nopLogger(), endpoint.Client()).Send(context.Background(), config, message, mon, hb)

			require.NoError(t, err)
			assert.Equal(t, tc.wantPriority, priority)
		})
	}
}

// A self-hosted NTFY server often has a self-signed certificate. Sending to it fails on the
// certificate unless the channel ignores TLS errors, and then it is sent.
func TestNTFYSendToASelfSignedServer(t *testing.T) {
	cases := []struct {
		name            string
		ignoreTlsErrors string
		wantSent        bool
	}{
		{"verified by default", ``, false},
		{"verified when not ignored", `, "ignore_tls_errors": false`, false},
		{"sent when ignored", `, "ignore_tls_errors": true`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body string
			endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				read, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				body = string(read)
			}))
			defer endpoint.Close()

			config := `{"server_url": "` + endpoint.URL + `", "topic": "peekaping", "authentication_type": "none"` + tc.ignoreTlsErrors + `}`
			message, mon, hb := goldenNotification(downEvent)
			// The client providers send with, which doesn't trust the test server's certificate
			err := NewNTFYSender(nopLogger(), NewHTTPClient()).Send(context.Background(), config, message, mon, hb)

			if tc.wantSent {
				require.NoError(t, err)
				assert.Equal(t, message, body)
			} else {
				require.Error(t, err)
				assert.ErrorContains(t, err, "certificate")
				assert.Empty(t, body, "nothing reached the server")
			}
		})
	}
}

// Ignoring TLS errors turns off the certificate check only: the guard of BLOCK_PRIVATE_TARGETS
// still refuses a server at a blocked address
func TestNTFYIgnoringTLSErrorsKeepsTheGuard(t *testing.T) {
	var reached bool
	endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
	}))
	defer endpoint.Close()

	guard := netguard.NewWithPrefixes(netip.MustParsePrefix("127.0.0.0/8"))
	config := `{"server_url": "` + endpoint.URL + `", "topic": "peekaping", "authentication_type": "none", "ignore_tls_errors": true}`
	message, mon, hb := goldenNotification(downEvent)
	err := NewNTFYSender(nopLogger(), NewGuardedHTTPClient(guard)).Send(context.Background(), config, message, mon, hb)

	require.Error(t, err)
	assert.ErrorIs(t, err, netguard.ErrBlocked)
	assert.False(t, reached)
}
