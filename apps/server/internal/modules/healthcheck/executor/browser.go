package executor

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"peekaping/internal/modules/shared"
	"peekaping/internal/netguard"
	"time"

	"go.uber.org/zap"
)

// BrowserType is the monitor type of a browser check
const BrowserType = "browser"

// DefaultBrowserConcurrency is how many pages a process has open in its browser at the same time
// unless BROWSER_CONCURRENCY says otherwise. Each one takes the browser's machine around 100 MB.
const DefaultBrowserConcurrency = 4

// pollInterval is how often a loaded page is asked whether it shows something yet
const pollInterval = 250 * time.Millisecond

// BrowserSettings are the browser that a process runs its browser checks in
type BrowserSettings struct {
	// URL is BROWSER_URL, the address of a Chromium's debugging port: http://chromium:9222, or the
	// ws:// address of a service that speaks the same protocol. Empty is no browser, and then every
	// browser check is Down.
	URL string
	// Concurrency is the most pages open at the same time; DefaultBrowserConcurrency when zero
	Concurrency int
}

// ValidateBrowserSettings checks BROWSER_URL and BROWSER_CONCURRENCY. Its errors leave the URL out,
// since it can hold a token.
func ValidateBrowserSettings(settings BrowserSettings) error {
	if settings.Concurrency < 0 {
		return errors.New("BROWSER_CONCURRENCY must be at least 1")
	}
	if settings.URL == "" {
		return nil
	}
	u, err := url.Parse(settings.URL)
	if err == nil && u.Hostname() != "" {
		switch u.Scheme {
		case "http", "https", "ws", "wss":
			return nil
		}
	}
	return errors.New("BROWSER_URL must be the address of a Chromium debugging port, such as http://chromium:9222 or ws://chromium:3000")
}

type BrowserConfig struct {
	Url                 string   `json:"url" validate:"required" example:"https://example.com"`
	AcceptedStatusCodes []string `json:"accepted_statuscodes" validate:"required,min=1,dive,accepted_statuscode"`
	// Keyword is a text the page has to show, in the same case. Empty checks for none.
	Keyword         string `json:"keyword"`
	IgnoreTlsErrors bool   `json:"ignore_tls_errors"`
	// Steps run in order once the page has loaded and shows the keyword
	Steps []BrowserStep `json:"steps,omitempty" validate:"max=50,dive"`
}

// BrowserExecutor loads a page in a Chromium that runs beside Peekaping. The check is Up when the
// page's load event fires, its HTTP status is accepted, the page shows the keyword and each step
// succeeds. The keyword and the steps are optional.
type BrowserExecutor struct {
	guarded
	logger   *zap.SugaredLogger
	settings BrowserSettings
	slots    chan struct{}
}

func NewBrowserExecutor(logger *zap.SugaredLogger, settings BrowserSettings) *BrowserExecutor {
	registerHTTPValidation()
	if settings.Concurrency <= 0 {
		settings.Concurrency = DefaultBrowserConcurrency
	}
	return &BrowserExecutor{logger: logger, settings: settings, slots: make(chan struct{}, settings.Concurrency)}
}

func (s *BrowserExecutor) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[BrowserConfig](configJSON)
}

func (s *BrowserExecutor) Validate(configJSON string) error {
	cfg, err := GenericUnmarshal[BrowserConfig](configJSON)
	if err != nil {
		return err
	}
	if err := GenericValidator(cfg); err != nil {
		return err
	}
	if _, err := cfg.target(); err != nil {
		return err
	}
	for i := range cfg.Steps {
		if err := cfg.Steps[i].validate(); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	return s.refusal()
}

// refusal is why no browser check runs while the guard is on. The browser makes the connections, for
// the page and for everything the page asks for, so the guard sees none of them.
func (s *BrowserExecutor) refusal() error {
	if s.on() {
		return fmt.Errorf("%w: browser checks don't run while BLOCK_PRIVATE_TARGETS is on", netguard.ErrBlocked)
	}
	return nil
}

// Targets lists the host of the page
func (s *BrowserExecutor) Targets(configJSON string) ([]string, error) {
	cfg, err := GenericUnmarshal[BrowserConfig](configJSON)
	if err != nil {
		return nil, err
	}
	target, err := cfg.target()
	if err != nil {
		return nil, err
	}
	return []string{target.Hostname()}, nil
}

// target is the URL to load. Its errors leave the URL out, since it can hold credentials. Only a web
// page is loaded: a file:// URL would read the disk of the browser's machine.
func (cfg *BrowserConfig) target() (*url.URL, error) {
	target, err := url.Parse(cfg.Url)
	if err != nil {
		return nil, errors.New("url is not a valid URL")
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" {
		return nil, errors.New("url must be an http:// or https:// URL with a host")
	}
	return target, nil
}

// WaitForSlot waits until the browser may open another page
func (s *BrowserExecutor) WaitForSlot(ctx context.Context) (release func(), err error) {
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *BrowserExecutor) Execute(ctx context.Context, m *Monitor, _ *Proxy) *Result {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(m.Timeout)*time.Second)
	defer cancel()
	startTime := time.Now()
	down := func(err error) *Result {
		s.logger.Infof("Browser check failed: %s, %s", m.Name, err.Error())
		return DownResult(err, startTime, time.Now())
	}

	cfg, target, err := s.prepare(m.Config)
	if err != nil {
		return down(err)
	}
	page, err := s.openPage(ctx, cfg)
	if err != nil {
		return down(err)
	}
	defer page.close()

	// The response time is the page's, without the time it took to reach the browser
	startTime = time.Now()
	check := &browserCheck{page: page, cfg: cfg, timeout: m.Timeout}
	status, err := check.run(ctx, target.String())
	if err != nil {
		return down(err)
	}
	message := fmt.Sprintf("%d - page loaded", status)
	if len(cfg.Steps) > 0 {
		message += fmt.Sprintf(", steps passed: %d", len(cfg.Steps))
	}
	return &Result{
		Status:    shared.MonitorStatusUp,
		Message:   message,
		StartTime: startTime,
		EndTime:   time.Now(),
	}
}

// browserCheck is one check of a page
type browserCheck struct {
	page    *browserPage
	cfg     *BrowserConfig
	timeout int // in seconds, for the messages
}

// browserPageError is what is wrong with a page itself: it failed to load, or its status isn't accepted
type browserPageError struct{ error }

// run loads the page, looks for the keyword and runs the steps. It returns the status of the page
// that the check ended on, or why the check is Down.
func (c *browserCheck) run(ctx context.Context, target string) (int, error) {
	if err := c.page.load(target); err != nil {
		return 0, c.failedToLoad(ctx, err)
	}
	status, err := c.until(ctx, func() (bool, error) {
		if c.cfg.Keyword == "" {
			return true, nil
		}
		tried, err := c.page.try(&BrowserStep{Action: browserExpectText, Value: c.cfg.Keyword})
		return tried.Done, err
	})
	var pageErr *browserPageError
	if err != nil && ctx.Err() != nil && !errors.As(err, &pageErr) {
		err = errors.New("the page loaded, but the keyword did not appear on it")
	}
	if err != nil {
		return status, err
	}
	return c.runSteps(ctx, status)
}

// until tries something on the page until it is done, since many pages fill themselves in after they
// have loaded. Before each try the page must have loaded with an accepted status: it may have sent the
// browser on to another page, which is judged like the first. It returns the status of the page.
func (c *browserCheck) until(ctx context.Context, try func() (bool, error)) (int, error) {
	for {
		status, err := c.page.settle()
		if err != nil {
			return status, c.failedToLoad(ctx, err)
		}
		if !isStatusAccepted(status, c.cfg.AcceptedStatusCodes) {
			return status, &browserPageError{fmt.Errorf("the page loaded with status: %d", status)}
		}
		if done, err := try(); err != nil || done {
			return status, err
		}
		select {
		case <-ctx.Done():
			return status, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

func (c *browserCheck) failedToLoad(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		err = fmt.Errorf("it did not finish loading within %ds", c.timeout)
	}
	return &browserPageError{fmt.Errorf("the page failed to load: %w", err)}
}

// prepare reads the config of a check, and says why the check can't run if it can't
func (s *BrowserExecutor) prepare(configJSON string) (*BrowserConfig, *url.URL, error) {
	cfg, err := GenericUnmarshal[BrowserConfig](configJSON)
	if err != nil {
		return nil, nil, err
	}
	target, err := cfg.target()
	if err != nil {
		return nil, nil, err
	}
	if err := s.refusal(); err != nil {
		return nil, nil, err
	}
	if s.settings.URL == "" {
		return nil, nil, errors.New("no browser is set up for browser checks: set BROWSER_URL")
	}
	return cfg, target, nil
}

// openPage opens an empty page for a check. The caller closes it.
func (s *BrowserExecutor) openPage(ctx context.Context, cfg *BrowserConfig) (*browserPage, error) {
	page, err := openBrowserPage(ctx, s.settings.URL)
	if err != nil {
		if ctx.Err() != nil {
			err = errors.New("it did not answer in time")
		}
		return nil, fmt.Errorf("could not open a page in the browser: %w", err)
	}
	if cfg.IgnoreTlsErrors {
		if err := page.ignoreTLSErrors(); err != nil {
			page.close()
			return nil, err
		}
	}
	if len(cfg.Steps) > 0 {
		if err := page.focus(); err != nil {
			page.close()
			return nil, err
		}
	}
	return page, nil
}
