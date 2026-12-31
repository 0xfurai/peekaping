package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// browserMessageLimit is the largest message taken from the browser. The messages are events and
	// short answers: the page's content stays in the browser.
	browserMessageLimit = 32 << 20
	// browserCloseWait is how long the messages that end a check may take to be written
	browserCloseWait = time.Second
	// showsTextScript looks for a text on the page. innerText leaves hidden text out, except when the
	// body itself is not displayed: then it is all of the body's text.
	showsTextScript = `!!document.body &&
		[document.documentElement, document.body].every((e) => getComputedStyle(e).display !== "none") &&
		document.body.innerText.includes(%s)`
)

// browserMessage is a message of the Chrome DevTools Protocol, either way: a command, its answer or
// an event. A command that is for a page has the session attached to the page.
type browserMessage struct {
	ID        int             `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// browserPage is a page of its own in the browser, in a browser context of its own, so that it
// shares no cookies or cache with any other check. It is used by one goroutine: an event is taken in
// while a command waits for its answer, or while the page loads.
type browserPage struct {
	conn         *websocket.Conn
	stopWatching func() bool
	lastID       int
	contextID    string
	session      string
	frame        string          // the main frame, which has the id of the target
	document     string          // the loader of the document that the main frame shows now
	statuses     map[string]int  // the HTTP status of each document of the main frame, by loader
	loaded       map[string]bool // the documents whose load event has fired, by loader
}

// openBrowserPage connects to the browser at the endpoint and opens an empty page. When ctx ends, the
// connection is closed, and with it goes the page.
func openBrowserPage(ctx context.Context, endpoint string) (*browserPage, error) {
	address, header, err := debuggerAddress(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	conn, resp, err := (&websocket.Dialer{}).DialContext(ctx, address, header)
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("the browser answered %s", resp.Status)
		}
		return nil, withoutURL(err)
	}
	conn.SetReadLimit(browserMessageLimit)
	p := &browserPage{
		conn:         conn,
		stopWatching: context.AfterFunc(ctx, func() { _ = conn.Close() }),
		statuses:     map[string]int{},
		loaded:       map[string]bool{},
	}
	if err := p.open(); err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

// debuggerAddress is the WebSocket address of the browser, and the headers to connect with. A ws://
// or wss:// endpoint is that address. An http:// or https:// one is asked for it, which is what
// Chromium's own debugging port needs, as the address changes each time Chromium starts.
func debuggerAddress(ctx context.Context, endpoint string) (string, http.Header, error) {
	base, err := url.Parse(endpoint)
	if err != nil {
		return "", nil, errors.New("BROWSER_URL is not a valid URL")
	}
	if base.Scheme == "ws" || base.Scheme == "wss" {
		return base.String(), nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("json", "version").String(), nil)
	if err != nil {
		return "", nil, errors.New("BROWSER_URL is not a valid URL")
	}
	header := http.Header{}
	if base.Scheme == "http" {
		// Chromium refuses a request for a host name other than localhost
		req.Host = "localhost"
		header.Set("Host", "localhost")
	}
	address, err := askForAddress(req)
	if err != nil {
		return "", nil, err
	}
	// The browser names itself as it was asked, localhost, so its host is the one of the endpoint
	address.Host = base.Host
	address.Scheme = "ws"
	if base.Scheme == "https" {
		address.Scheme = "wss"
	}
	if address.RawQuery == "" {
		address.RawQuery = base.RawQuery
	}
	return address.String(), header, nil
}

// askForAddress sends the request to the debugging port, and returns the WebSocket address it answers with
func askForAddress(req *http.Request) (*url.URL, error) {
	// The browser is the install's own, so no proxy of the environment stands between
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the browser answered %s", resp.Status)
	}
	var version struct {
		DebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&version); err != nil || version.DebuggerURL == "" {
		return nil, errors.New("what answers at BROWSER_URL is not a Chromium debugging port")
	}
	address, err := url.Parse(version.DebuggerURL)
	if err != nil {
		return nil, errors.New("the browser gave an address that is not a valid URL")
	}
	return address, nil
}

// withoutURL drops the URL that an HTTP client's error quotes, since the browser's can hold a token
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

func (p *browserPage) open() error {
	var browserContext struct {
		ID string `json:"browserContextId"`
	}
	// disposeOnDetach: the browser drops the page also when this process dies in the middle of a check
	if err := p.call("Target.createBrowserContext", map[string]any{"disposeOnDetach": true}, &browserContext); err != nil {
		return err
	}
	p.contextID = browserContext.ID
	var target struct {
		ID string `json:"targetId"`
	}
	if err := p.call("Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": p.contextID}, &target); err != nil {
		return err
	}
	p.frame = target.ID
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := p.call("Target.attachToTarget", map[string]any{"targetId": target.ID, "flatten": true}, &attached); err != nil {
		return err
	}
	if err := p.call("Browser.setDownloadBehavior", map[string]any{"behavior": "deny", "browserContextId": p.contextID}, nil); err != nil {
		return err
	}
	p.session = attached.SessionID
	for _, method := range []string{"Page.enable", "Network.enable", "Inspector.enable"} {
		if err := p.call(method, nil, nil); err != nil {
			return err
		}
	}
	return p.call("Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}, nil)
}

func (p *browserPage) ignoreTLSErrors() error {
	return p.call("Security.setIgnoreCertificateErrors", map[string]any{"ignore": true}, nil)
}

// load goes to the URL and waits until the page has loaded, as settle does
func (p *browserPage) load(target string) (int, error) {
	var navigation struct {
		LoaderID  string `json:"loaderId"`
		ErrorText string `json:"errorText"`
	}
	if err := p.call("Page.navigate", map[string]any{"url": target}, &navigation); err != nil {
		return 0, err
	}
	if navigation.ErrorText != "" {
		return 0, errors.New(navigation.ErrorText)
	}
	p.document = navigation.LoaderID
	return p.settle()
}

// settle waits for the load event of the page and returns the HTTP status of the page. A page that
// sends the browser on to another while it loads has the status of the last one.
func (p *browserPage) settle() (int, error) {
	for !p.loaded[p.document] {
		if _, err := p.read(); err != nil {
			return 0, err
		}
	}
	return p.statuses[p.document], nil
}

// shows reports whether the text is on the page as a person sees it: a text that is hidden, or only
// in the page's source, is not. It is false while the page has no content yet, and when the page
// gave way to another one, which has a status of its own, during the look.
func (p *browserPage) shows(text string) (bool, error) {
	quoted, err := json.Marshal(text)
	if err != nil {
		return false, err
	}
	document := p.document
	var evaluated struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
	}
	err = p.call("Runtime.evaluate", map[string]any{
		"expression":    fmt.Sprintf(showsTextScript, quoted),
		"returnByValue": true,
	}, &evaluated)
	var refused *browserRefusal
	if errors.As(err, &refused) {
		// The page is on its way to another one, which has no content yet
		return false, nil
	}
	return evaluated.Result.Value == true && p.document == document, err
}

// close drops the page and the connection
func (p *browserPage) close() {
	p.stopWatching()
	if p.contextID != "" {
		p.session = ""
		_ = p.conn.SetWriteDeadline(time.Now().Add(browserCloseWait))
		_ = p.send("Target.disposeBrowserContext", map[string]any{"browserContextId": p.contextID})
	}
	message := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
	_ = p.conn.WriteControl(websocket.CloseMessage, message, time.Now().Add(browserCloseWait))
	_ = p.conn.Close()
}

// browserRefusal is the browser's answer to a command it could not carry out
type browserRefusal struct{ method, message string }

func (e *browserRefusal) Error() string {
	return fmt.Sprintf("the browser refused %s: %s", e.method, e.message)
}

// call sends a command and waits for its answer, which it decodes into result unless that is nil
func (p *browserPage) call(method string, params map[string]any, result any) error {
	if err := p.send(method, params); err != nil {
		return err
	}
	id := p.lastID
	for {
		message, err := p.read()
		if err != nil {
			return err
		}
		switch {
		case message.ID != id:
			continue
		case message.Error != nil:
			return &browserRefusal{method: method, message: message.Error.Message}
		case result == nil:
			return nil
		}
		return json.Unmarshal(message.Result, result)
	}
}

func (p *browserPage) send(method string, params map[string]any) error {
	p.lastID++
	command := map[string]any{"id": p.lastID, "method": method}
	if params != nil {
		command["params"] = params
	}
	if p.session != "" {
		command["sessionId"] = p.session
	}
	return p.conn.WriteJSON(command)
}

// read takes the next message, and takes in what it tells of the page
func (p *browserPage) read() (*browserMessage, error) {
	var message browserMessage
	if err := p.conn.ReadJSON(&message); err != nil {
		return nil, fmt.Errorf("lost the connection to the browser: %w", err)
	}
	if message.Method != "" && message.SessionID == p.session {
		if err := p.event(&message); err != nil {
			return nil, err
		}
	}
	return &message, nil
}

func (p *browserPage) event(message *browserMessage) error {
	var params struct {
		FrameID  string `json:"frameId"`
		LoaderID string `json:"loaderId"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Frame    struct {
			ID       string `json:"id"`
			LoaderID string `json:"loaderId"`
		} `json:"frame"`
		Response struct {
			Status int `json:"status"`
		} `json:"response"`
	}
	switch message.Method {
	case "Network.responseReceived", "Page.lifecycleEvent", "Page.frameNavigated":
		if err := json.Unmarshal(message.Params, &params); err != nil {
			return fmt.Errorf("the browser sent a message that can't be read: %w", err)
		}
		switch {
		case params.Frame.ID == p.frame:
			p.document = params.Frame.LoaderID
		case params.FrameID != p.frame:
		case params.Name == "load":
			p.loaded[params.LoaderID] = true
		case params.Type == "Document":
			p.statuses[params.LoaderID] = params.Response.Status
		}
	case "Page.javascriptDialogOpening":
		// An alert stops the page until someone closes it
		return p.send("Page.handleJavaScriptDialog", map[string]any{"accept": true})
	case "Inspector.targetCrashed":
		return errors.New("the page crashed in the browser")
	}
	return nil
}
