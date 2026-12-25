package executor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"peekaping/internal/modules/shared"
	"peekaping/internal/netguard"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// webSocketCheck runs a check with the config, given as the fields of its JSON
func webSocketCheck(t *testing.T, config map[string]any) *Result {
	t.Helper()
	encoded, err := json.Marshal(config)
	require.NoError(t, err)
	monitor := &Monitor{ID: "ws", Type: "websocket", Name: "Socket", Timeout: 2, Config: string(encoded)}
	return NewWebSocketExecutor(zap.NewNop().Sugar()).Execute(context.Background(), monitor, nil)
}

// webSocketServer accepts every upgrade, picking from the subprotocols, and hands over the request
// and the code the client closed with
func webSocketServer(t *testing.T, start func(http.Handler) *httptest.Server, subprotocols ...string) (url string, requests chan *http.Request, closed chan int) {
	t.Helper()
	requests, closed = make(chan *http.Request, 1), make(chan int, 1)
	upgrader := websocket.Upgrader{Subprotocols: subprotocols}
	server := start(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		requests <- r
		_, _, err = conn.ReadMessage()
		var closeErr *websocket.CloseError
		if assert.ErrorAs(t, err, &closeErr) {
			closed <- closeErr.Code
		}
	}))
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http"), requests, closed
}

func TestWebSocketExecutor_Execute_UpWhenTheUpgradeSucceeds(t *testing.T) {
	url, _, closed := webSocketServer(t, httptest.NewServer)

	result := webSocketCheck(t, map[string]any{"url": url})

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	assert.Equal(t, "WebSocket connection opened", result.Message)
	assert.Equal(t, websocket.CloseNormalClosure, <-closed, "the connection is closed properly")
}

func TestWebSocketExecutor_Execute_SendsHeadersAndTheURLsCredentials(t *testing.T) {
	url, requests, _ := webSocketServer(t, httptest.NewServer)
	withCredentials := strings.Replace(url, "ws://", "ws://ann:s3cret@", 1)

	result := webSocketCheck(t, map[string]any{"url": withCredentials + "/feed?room=1", "headers": `{"X-Api-Key": "k"}`})

	require.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
	request := <-requests
	assert.Equal(t, "/feed?room=1", request.RequestURI)
	assert.Equal(t, "k", request.Header.Get("X-Api-Key"))
	assert.Contains(t, request.UserAgent(), "peekaping/")
	user, password, ok := request.BasicAuth()
	assert.True(t, ok)
	assert.Equal(t, "ann:s3cret", user+":"+password)
}

func TestWebSocketExecutor_Execute_AnAuthorizationHeaderWinsOverTheURL(t *testing.T) {
	url, requests, _ := webSocketServer(t, httptest.NewServer)
	withCredentials := strings.Replace(url, "ws://", "ws://ann:s3cret@", 1)

	webSocketCheck(t, map[string]any{"url": withCredentials, "headers": `{"Authorization": "Bearer t"}`})

	assert.Equal(t, "Bearer t", (<-requests).Header.Get("Authorization"))
}

func TestWebSocketExecutor_Execute_DownWhenTheServerRefusesTheUpgrade(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusForbidden)
	}))
	defer server.Close()

	result := webSocketCheck(t, map[string]any{"url": "ws" + strings.TrimPrefix(server.URL, "http"), "ignore_accept_header": true})

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Equal(t, "WebSocket connection failed: the server answered 403 Forbidden instead of upgrading", result.Message)
}

func TestWebSocketExecutor_Execute_DownWhenNothingListens(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	server.Close()

	result := webSocketCheck(t, map[string]any{"url": url})

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Contains(t, result.Message, "refused")
}

func TestWebSocketExecutor_Execute_DownWhenTheServerNeverAnswers(t *testing.T) {
	address, _ := silentServer(t)

	result := webSocketCheck(t, map[string]any{"url": "ws://" + address})

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Contains(t, result.Message, "timeout")
}

func TestWebSocketExecutor_Execute_StopsWaitingWhenTheCheckIsCancelled(t *testing.T) {
	address, _ := silentServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	monitor := &Monitor{ID: "ws", Type: "websocket", Name: "Socket", Timeout: 30, Config: `{"url":"ws://` + address + `"}`}

	started := time.Now()
	result := NewWebSocketExecutor(zap.NewNop().Sugar()).Execute(ctx, monitor, nil)

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Less(t, time.Since(started), 10*time.Second)
}

func TestWebSocketExecutor_Execute_Subprotocols(t *testing.T) {
	for _, tc := range []struct {
		name, offered string
		supported     []string
		status        shared.MonitorStatus
		message       string
	}{
		{"one the server speaks", "mqtt, graphql-ws", []string{"graphql-ws"}, shared.MonitorStatusUp, "WebSocket connection opened"},
		{"none the server speaks", "mqtt, stomp", []string{"graphql-ws"}, shared.MonitorStatusDown,
			"WebSocket connection failed: the server accepted none of the subprotocols: mqtt, stomp"},
		{"only separators offer none", " , ", []string{"graphql-ws"}, shared.MonitorStatusUp, "WebSocket connection opened"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url, _, _ := webSocketServer(t, httptest.NewServer, tc.supported...)

			result := webSocketCheck(t, map[string]any{"url": url, "subprotocols": tc.offered})

			assert.Equal(t, tc.status, result.Status)
			assert.Equal(t, tc.message, result.Message)
		})
	}
}

// rawServer answers every request with the bytes of the response, whatever was asked
func rawServer(t *testing.T, response string) (url string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, buffered, err := w.(http.Hijacker).Hijack()
		if !assert.NoError(t, err) {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(buffered, response)
		_ = buffered.Flush()
	}))
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http")
}

func TestWebSocketExecutor_Execute_AWrongAcceptHeaderIsDownUnlessIgnored(t *testing.T) {
	url := rawServer(t, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: WebSocket\r\nConnection: keep-alive, Upgrade\r\nSec-WebSocket-Accept: wrong\r\n\r\n")

	strict := webSocketCheck(t, map[string]any{"url": url})
	assert.Equal(t, shared.MonitorStatusDown, strict.Status)
	assert.Equal(t, "WebSocket connection failed: the server sent an invalid Sec-WebSocket-Accept header", strict.Message)

	ignored := webSocketCheck(t, map[string]any{"url": url, "ignore_accept_header": true})
	assert.Equal(t, shared.MonitorStatusUp, ignored.Status, ignored.Message)

	// The subprotocol is still checked
	offered := webSocketCheck(t, map[string]any{"url": url, "ignore_accept_header": true, "subprotocols": "mqtt"})
	assert.Equal(t, shared.MonitorStatusDown, offered.Status)
}

func TestWebSocketExecutor_Execute_IgnoringTheAcceptHeaderStillNeedsAnUpgrade(t *testing.T) {
	url := rawServer(t, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: h2c\r\nConnection: Upgrade\r\n\r\n")

	result := webSocketCheck(t, map[string]any{"url": url, "ignore_accept_header": true})

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Equal(t, "WebSocket connection failed: the server's answer is not a WebSocket upgrade", result.Message)
}

func TestWebSocketExecutor_Execute_ASelfSignedCertificateIsDownUnlessIgnored(t *testing.T) {
	url, _, _ := webSocketServer(t, httptest.NewTLSServer)
	require.True(t, strings.HasPrefix(url, "wss://"))

	strict := webSocketCheck(t, map[string]any{"url": url})
	assert.Equal(t, shared.MonitorStatusDown, strict.Status)
	assert.Contains(t, strict.Message, "certificate")

	ignored := webSocketCheck(t, map[string]any{"url": url, "ignore_tls_errors": true})
	assert.Equal(t, shared.MonitorStatusUp, ignored.Status, ignored.Message)
}

func TestWebSocketExecutor_DialsThroughTheGuard(t *testing.T) {
	url, requests, _ := webSocketServer(t, httptest.NewServer)
	// A name passes when the monitor is saved, so it is the dial that has to refuse it
	url = strings.Replace(url, "127.0.0.1", "localhost", 1)
	monitor := &Monitor{Type: "websocket", Name: "Socket", Timeout: 2, Config: `{"url": "` + url + `"}`}

	result := guardedExecutor(t, "websocket", netguard.New(true)).Execute(context.Background(), monitor, nil)

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Contains(t, result.Message, netguard.ErrBlocked.Error())
	assert.Empty(t, requests)
}

func TestWebSocketExecutor_Validate(t *testing.T) {
	executor := NewWebSocketExecutor(zap.NewNop().Sugar())
	for _, valid := range []string{
		`{"url": "ws://example.com"}`,
		`{"url": "wss://example.com:8443/socket?x=1", "headers": "{\"A\": \"b\"}", "subprotocols": "mqtt", "ignore_tls_errors": true, "ignore_accept_header": true}`,
	} {
		assert.NoError(t, executor.Validate(valid), valid)
	}
	for _, invalid := range []string{
		`{}`,
		`{"url": "https://example.com"}`,
		`{"url": "example.com"}`,
		`{"url": "ws://"}`,
		`{"url": "ws://:80"}`,
		`{"url": "ws://example.com/%zz"}`,
		`{"url": "ws://example.com", "headers": "not json"}`,
		`{"url": "ws://example.com", "headers": "[1]"}`,
		`{"url": "ws://example.com", "headers": "{\"A\": 1}"}`,
		`{"url": "ws://example.com", "unknown": 1}`,
	} {
		assert.Error(t, executor.Validate(invalid), invalid)
	}
}

func TestWebSocketExecutor_TargetsListsTheHost(t *testing.T) {
	registry := NewExecutorRegistry(zap.NewNop().Sugar())

	assert.Equal(t, []string{"example.com"}, registry.Targets("websocket", `{"url": "wss://ann:pw@example.com:8443/feed"}`))
	assert.Empty(t, registry.Targets("websocket", `{"url": "nonsense"}`))
}
