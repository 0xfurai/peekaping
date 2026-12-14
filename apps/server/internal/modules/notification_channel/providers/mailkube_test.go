package providers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const mailkubeTestConfig = `{"api_key": "mk_test_key", "from_email": "alerts@example.com", "to_email": "oncall@example.com"}`

// mailkubeEndpoint answers every request with status and body
func mailkubeEndpoint(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(endpoint.Close)
	return endpoint
}

// The SDK reads its key and base URL from the environment when they aren't given. The server's
// environment must not decide where a channel's key goes, nor which key it sends.
func TestMailkubeSender_IgnoresTheSDKEnvironment(t *testing.T) {
	t.Setenv("MAILKUBE_BASE_URL", "https://mailkube.example.net/")
	t.Setenv("MAILKUBE_API_KEY", "mk_from_env")
	transport := &recordingTransport{endpoint: mailkubeEndpoint(t, http.StatusOK, `{"id": "email-1"}`)}

	err := NewMailkubeSender(nopLogger(), &http.Client{Transport: transport}).
		Send(context.Background(), mailkubeTestConfig, "Monitor is down", testMonitor(), testHeartbeat())

	require.NoError(t, err)
	require.Len(t, transport.requests, 1)
	assert.True(t, strings.HasPrefix(transport.requests[0], "POST https://api.mailkube.com/mta/v1/emails\n"), transport.requests[0])
	assert.Contains(t, transport.requests[0], "Authorization: Bearer mk_test_key\n")
}

func TestMailkubeSubject(t *testing.T) {
	bindings := PrepareTemplateBindings(testMonitor(), testHeartbeat(), "Line one\nLine two")

	cases := []struct {
		name     string
		template string
		want     string
	}{
		{"no template", "", defaultEmailSubject},
		{"a template that fails", "{{ name | nofilter }}", defaultEmailSubject},
		{"a template that renders to blank", "{% if false %}x{% endif %} \n\t", defaultEmailSubject},
		{"line breaks and tabs become spaces", "{{ msg }}\t{{ status }}", "Line one Line two DOWN"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, mailkubeSubject(tc.template, bindings))
		})
	}

	t.Run("a long subject is cut at 255 characters", func(t *testing.T) {
		subject := mailkubeSubject(strings.Repeat("é", 300), bindings)

		assert.Equal(t, mailkubeMaxSubject, utf8.RuneCountInString(subject))
		assert.True(t, utf8.ValidString(subject))
	})
}

func TestMailkubeSender_Validate(t *testing.T) {
	sender := NewMailkubeSender(nopLogger(), nil)

	refused := map[string]string{
		"no api key":                `{"from_email": "alerts@example.com", "to_email": "oncall@example.com"}`,
		"a sender that isn't one":   `{"api_key": "mk_test_key", "from_email": "alerts", "to_email": "oncall@example.com"}`,
		"no recipient":              `{"api_key": "mk_test_key", "from_email": "alerts@example.com"}`,
		"recipients that are blank": `{"api_key": "mk_test_key", "from_email": "alerts@example.com", "to_email": " , "}`,
		"a config that is not JSON": `{`,
	}
	for name, config := range refused {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, sender.Validate(config))
		})
	}
	assert.EqualError(t, sender.Validate(`{"api_key": "mk_test_key", "from_email": "alerts@example.com", "to_email": " , "}`), "to_email has no address")

	assert.NoError(t, sender.Validate(mailkubeTestConfig))
	assert.NoError(t, sender.Validate(`{"api_key": "mk_test_key", "from_email": "alerts@example.com", "to_email": " , oncall@example.com,, ", "cc_email": " , "}`))
}

// Mailkube's error envelope may come without a message: the error then ends with the error's name
func TestMailkubeSender_ErrorWithoutAMessage(t *testing.T) {
	endpoint := mailkubeEndpoint(t, http.StatusTooManyRequests, `{"name": "rate_limit_exceeded", "statusCode": 429}`)

	err := NewMailkubeSender(nopLogger(), &http.Client{Transport: &recordingTransport{endpoint: endpoint}}).
		Send(context.Background(), mailkubeTestConfig, "Monitor is down", testMonitor(), testHeartbeat())

	assert.EqualError(t, err, "Mailkube API error: 429 rate_limit_exceeded")
}
