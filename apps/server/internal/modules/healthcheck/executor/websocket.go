package executor

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"peekaping/internal/modules/shared"
	"peekaping/internal/version"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

type WebSocketConfig struct {
	Url string `json:"url" validate:"required" example:"wss://example.com/socket"`
	// Headers is a JSON object of the headers the upgrade request carries, as an HTTP monitor's
	Headers string `json:"headers" validate:"omitempty,json"`
	// Subprotocols are the subprotocols to offer, separated by commas. The server has to pick one.
	Subprotocols    string `json:"subprotocols" example:"graphql-ws, mqtt"`
	IgnoreTlsErrors bool   `json:"ignore_tls_errors"`
	// IgnoreAcceptHeader takes an upgrade whose Sec-WebSocket-Accept header is wrong or missing
	IgnoreAcceptHeader bool `json:"ignore_accept_header"`
}

// closeWait is how long the close message of a check may take to be written
const closeWait = time.Second

// protocolHeader is the canonical form of Sec-WebSocket-Protocol
const protocolHeader = "Sec-Websocket-Protocol"

// WebSocketExecutor opens a WebSocket connection. The check is Up when the server accepts the
// upgrade; the connection is then closed without exchanging messages.
type WebSocketExecutor struct {
	guarded
	logger *zap.SugaredLogger
}

func NewWebSocketExecutor(logger *zap.SugaredLogger) *WebSocketExecutor {
	return &WebSocketExecutor{logger: logger}
}

func (s *WebSocketExecutor) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[WebSocketConfig](configJSON)
}

func (s *WebSocketExecutor) Validate(configJSON string) error {
	cfg, err := GenericUnmarshal[WebSocketConfig](configJSON)
	if err != nil {
		return err
	}
	if err := GenericValidator(cfg); err != nil {
		return err
	}
	if _, err := cfg.target(); err != nil {
		return err
	}
	_, err = cfg.requestHeader()
	return err
}

// Targets lists the host a WebSocket check dials
func (s *WebSocketExecutor) Targets(configJSON string) ([]string, error) {
	cfg, err := GenericUnmarshal[WebSocketConfig](configJSON)
	if err != nil {
		return nil, err
	}
	target, err := cfg.target()
	if err != nil {
		return nil, err
	}
	return []string{target.Hostname()}, nil
}

// target is the URL to connect to. Its errors leave the URL out, since it can hold credentials.
func (cfg *WebSocketConfig) target() (*url.URL, error) {
	target, err := url.Parse(cfg.Url)
	if err != nil {
		return nil, errors.New("url is not a valid URL")
	}
	if (target.Scheme != "ws" && target.Scheme != "wss") || target.Hostname() == "" {
		return nil, errors.New("url must be a ws:// or wss:// URL with a host")
	}
	return target, nil
}

// requestHeader is what the upgrade request carries besides the headers of the handshake
func (cfg *WebSocketConfig) requestHeader() (http.Header, error) {
	header := http.Header{}
	header.Set("User-Agent", "peekaping/"+version.Version)
	if cfg.Headers == "" {
		return header, nil
	}
	var configured map[string]string
	if err := json.Unmarshal([]byte(cfg.Headers), &configured); err != nil {
		return nil, errors.New("headers must be a JSON object with text values")
	}
	for name, value := range configured {
		header.Set(name, value)
	}
	return header, nil
}

// subprotocols lists the subprotocols the config names
func (cfg *WebSocketConfig) subprotocols() []string {
	var names []string
	for name := range strings.SplitSeq(cfg.Subprotocols, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func (s *WebSocketExecutor) Execute(ctx context.Context, m *Monitor, proxyModel *Proxy) *Result {
	startTime := time.Now()
	cfg, err := GenericUnmarshal[WebSocketConfig](m.Config)
	if err == nil {
		err = s.upgrade(ctx, cfg, time.Duration(m.Timeout)*time.Second)
	}
	endTime := time.Now()

	if err != nil {
		s.logger.Infof("WebSocket check failed: %s, %s", m.Name, err.Error())
		return DownResult(fmt.Errorf("WebSocket connection failed: %w", err), startTime, endTime)
	}
	return &Result{
		Status:    shared.MonitorStatusUp,
		Message:   "WebSocket connection opened",
		StartTime: startTime,
		EndTime:   endTime,
	}
}

// upgrade opens the connection and closes it again, and returns why it could not be opened
func (s *WebSocketExecutor) upgrade(ctx context.Context, cfg *WebSocketConfig, timeout time.Duration) error {
	target, err := cfg.target()
	if err != nil {
		return err
	}
	header, err := cfg.requestHeader()
	if err != nil {
		return err
	}
	moveCredentials(target, header)

	// The dialer heeds a cancelled context only until the connection is made, so a check that is
	// cancelled while it waits for the server's answer closes the connection itself
	dial := s.dialer(&net.Dialer{}).DialContext
	stopWatching := func() bool { return true }
	defer func() { stopWatching() }()

	offered := cfg.subprotocols()
	dialer := websocket.Dialer{
		NetDialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dial(dialCtx, network, addr)
			if err == nil {
				stopWatching = context.AfterFunc(ctx, func() { _ = conn.Close() })
			}
			return conn, err
		},
		TLSClientConfig:  &tls.Config{InsecureSkipVerify: cfg.IgnoreTlsErrors}, // #nosec G402 -- the monitor's own setting
		HandshakeTimeout: timeout,
		Subprotocols:     offered,
	}
	conn, resp, err := dialer.DialContext(ctx, target.String(), header)
	if conn != nil {
		defer func() {
			message := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
			_ = conn.WriteControl(websocket.CloseMessage, message, time.Now().Add(closeWait))
			_ = conn.Close()
		}()
	}
	if errors.Is(err, websocket.ErrBadHandshake) && resp != nil {
		err = handshakeError(resp, cfg.IgnoreAcceptHeader)
	}
	if err != nil {
		return err
	}
	if len(offered) > 0 {
		return checkSubprotocol(offered, resp.Header.Get(protocolHeader))
	}
	return nil
}

// moveCredentials takes the credentials out of the URL, which the dialer refuses, and puts them in
// the header they stand for, unless the config sets that header itself
func moveCredentials(target *url.URL, header http.Header) {
	if target.User == nil {
		return
	}
	if header.Get("Authorization") == "" {
		password, _ := target.User.Password()
		credentials := target.User.Username() + ":" + password
		header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(credentials)))
	}
	target.User = nil
}

// handshakeError says what is wrong with an answer the dialer didn't take as an upgrade. It is nil
// when only the Sec-WebSocket-Accept header is wrong and that is ignored.
func handshakeError(resp *http.Response, ignoreAcceptHeader bool) error {
	switch {
	case resp.StatusCode != http.StatusSwitchingProtocols:
		return fmt.Errorf("the server answered %s instead of upgrading", resp.Status)
	case !headerHasToken(resp.Header, "Upgrade", "websocket"), !headerHasToken(resp.Header, "Connection", "upgrade"):
		return errors.New("the server's answer is not a WebSocket upgrade")
	case ignoreAcceptHeader:
		return nil
	default:
		return errors.New("the server sent an invalid Sec-WebSocket-Accept header")
	}
}

// headerHasToken reports whether the header's comma-separated values hold the token, in any case
func headerHasToken(header http.Header, name, token string) bool {
	for _, value := range header.Values(name) {
		for part := range strings.SplitSeq(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// checkSubprotocol checks that the server picked one of the subprotocols it was offered
func checkSubprotocol(offered []string, picked string) error {
	if picked == "" {
		return fmt.Errorf("the server accepted none of the subprotocols: %s", strings.Join(offered, ", "))
	}
	if !slices.Contains(offered, picked) {
		return fmt.Errorf("the server picked a subprotocol it was not offered: %s", picked)
	}
	return nil
}
