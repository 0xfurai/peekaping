package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppriseValidate(t *testing.T) {
	tests := []struct {
		name, config string
		// wantErr is part of the error, and empty for a config that is valid
		wantErr string
	}{
		{"one URL", `{"server_url": "http://apprise:8000", "send_to": "urls", "apprise_urls": "mailto://user:pass@example.com"}`, ""},
		{"URLs among blank lines", `{"server_url": "http://apprise:8000", "send_to": "urls", "apprise_urls": "\ntgram://t/1\r\n\n  ntfy://topic  \n"}`, ""},
		{"a configuration key", `{"server_url": "http://apprise:8000", "send_to": "config_key", "config_key": "Home_ops-1"}`, ""},
		{"no server", `{"send_to": "config_key", "config_key": "home"}`, "ServerURL"},
		{"a server that is not a URL", `{"server_url": "apprise", "send_to": "config_key", "config_key": "home"}`, "ServerURL"},
		{"nothing said to send to", `{"server_url": "http://apprise:8000", "apprise_urls": "tgram://t/1"}`, "SendTo"},
		{"URLs left out", `{"server_url": "http://apprise:8000", "send_to": "urls", "config_key": "home"}`, "AppriseURLs"},
		{"URLs that are blank", `{"server_url": "http://apprise:8000", "send_to": "urls", "apprise_urls": " \n "}`, "at least one URL"},
		{"a key left out", `{"server_url": "http://apprise:8000", "send_to": "config_key", "apprise_urls": "tgram://t/1"}`, "ConfigKey"},
		{"a key that leaves the notify path", `{"server_url": "http://apprise:8000", "send_to": "config_key", "config_key": "../del/home"}`, "config_key may only hold"},
		{"a format Apprise doesn't have", `{"server_url": "http://apprise:8000", "send_to": "config_key", "config_key": "home", "format": "rtf"}`, "Format"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := NewAppriseSender(nopLogger(), http.DefaultClient).Validate(tc.config)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// The API answers with the error, and the line may be a credential pasted without its service
func TestAppriseValidate_NamesABadURLWithoutRepeatingIt(t *testing.T) {
	err := NewAppriseSender(nopLogger(), http.DefaultClient).Validate(
		`{"server_url": "http://apprise:8000", "send_to": "urls", "apprise_urls": "tgram://t/1\nsecret-token"}`)

	require.ErrorContains(t, err, "URL 2")
	assert.NotContains(t, err.Error(), "secret-token")
}

// Apprise answers 200 to a request with one valid URL among others it can't read, so each URL has
// to go in a request of its own for the bad one to be reported
func TestAppriseSend_ReportsTheURLThatFailedAndSendsToTheOthers(t *testing.T) {
	var mu sync.Mutex
	var received []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			URLs string `json:"urls"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		mu.Lock()
		received = append(received, body.URLs)
		mu.Unlock()
		if body.URLs == "nope://secret-token" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error": "There was no valid URLs provided to notify"}`))
		}
	}))
	defer server.Close()
	cfg := `{"server_url": "` + server.URL + `", "send_to": "urls", "apprise_urls": "tgram://t/1\r\nnope://secret-token\n\nntfy://topic"}`

	err := NewAppriseSender(nopLogger(), server.Client()).Send(context.Background(), cfg, "Monitor is down", testMonitor(), testHeartbeat())

	assert.EqualError(t, err, "Apprise URL 2: Apprise request failed with status 400: There was no valid URLs provided to notify")
	assert.ElementsMatch(t, []string{"tgram://t/1", "nope://secret-token", "ntfy://topic"}, received)
}
