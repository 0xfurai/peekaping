package domain_expiry

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"peekaping/internal/modules/events"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace/workspaceid"

	"go.uber.org/zap"
)

const (
	// checkEvery is how often a pass looks for domains to look up and notifications to send
	checkEvery = time.Minute
	// lookupEvery is how long a lookup's answer is good for, and retryAfter how long a failure is
	lookupEvery = 24 * time.Hour
	retryAfter  = time.Hour
	// maxLookups is how many domains one pass looks up, one after another so that no registry gets
	// them all at once. The next pass goes on with the rest.
	maxLookups = 20
	// renewedBy is how much later a date must be to mean the domain was renewed
	renewedBy = 24 * time.Hour

	monitorPageSize = 500
)

// MonitorSource lists the monitors whose domain is watched. The monitor repository is one.
type MonitorSource interface {
	// FindDomainExpiryPaginatedAnyWorkspace returns a page of the monitors that run and have the
	// setting on
	FindDomainExpiryPaginatedAnyWorkspace(ctx context.Context, page int, limit int) ([]*shared.Monitor, error)
}

type Service interface {
	// Get returns what is known of the monitor's domain, nil when it was not looked at yet
	Get(ctx context.Context, m *shared.Monitor) (*Info, error)
	// Check makes one pass: it looks up the domains that are due and publishes the notifications that
	// are. One process at a time may run it.
	Check(ctx context.Context) error
	// Run makes a pass every minute until ctx is done
	Run(ctx context.Context)
}

type ServiceImpl struct {
	repository Repository
	monitors   MonitorSource
	registry   *executor.ExecutorRegistry
	lookup     Lookup
	eventBus   events.EventBus
	logger     *zap.SugaredLogger
	now        func() time.Time
}

func NewService(repository Repository, monitors MonitorSource, registry *executor.ExecutorRegistry, lookup Lookup, eventBus events.EventBus, logger *zap.SugaredLogger) *ServiceImpl {
	return &ServiceImpl{
		repository: repository, monitors: monitors, registry: registry, lookup: lookup, eventBus: eventBus,
		logger: logger.Named("[domain-expiry]"), now: time.Now,
	}
}

func (s *ServiceImpl) Get(ctx context.Context, m *shared.Monitor) (*Info, error) {
	state, err := s.repository.FindByMonitorID(ctx, m.ID)
	if err != nil || state == nil {
		return nil, err
	}
	if state.Domain != domainOf(s.registry, m) {
		// The target changed since, and the new one was not looked at yet
		return nil, nil
	}
	info := &Info{Domain: state.Domain, ExpiresAt: state.ExpiresAt, CheckedAt: state.CheckedAt, Reason: state.Reason}
	if state.ExpiresAt != nil {
		days := daysRemaining(*state.ExpiresAt, s.now())
		info.DaysRemaining = &days
	}
	return info, nil
}

func (s *ServiceImpl) Run(ctx context.Context) {
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()
	for {
		if err := s.Check(ctx); err != nil && ctx.Err() == nil {
			s.logger.Errorw("Failed to check when the monitors' domains expire", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// watched is a monitor's domain as the pass has it
type watched struct {
	workspaceID workspaceid.ID
	state       *State
}

func (s *ServiceImpl) Check(ctx context.Context) error {
	monitors, err := s.watchedMonitors(ctx)
	if err != nil || len(monitors) == 0 {
		return err
	}
	states, err := s.repository.FindAllAnyWorkspace(ctx)
	if err != nil {
		return fmt.Errorf("read the domains' states: %w", err)
	}

	domains, byDomain := s.groupByDomain(monitors, states)
	var failures []error
	lookups := 0
	for _, domain := range domains {
		group := byDomain[domain]
		// Without a domain there is nothing to ask a registry, so it takes none of the pass's lookups
		due := s.isDue(group) && (domain == "" || lookups < maxLookups)
		if due && domain != "" {
			lookups++
		}
		failures = append(failures, s.checkDomain(ctx, domain, group, due))
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}

// groupByDomain gives the domains, the one that waits longest for its lookup first, and the monitors
// on each. Without that order, many domains whose lookups keep failing would take every pass.
func (s *ServiceImpl) groupByDomain(monitors []*shared.Monitor, states map[string]*State) ([]string, map[string][]watched) {
	var domains []string
	byDomain := map[string][]watched{}
	for _, m := range monitors {
		domain := domainOf(s.registry, m)
		state := states[m.ID]
		if state == nil || state.Domain != domain {
			// A monitor moved to another domain starts over
			state = &State{MonitorID: m.ID, Domain: domain}
		}
		if byDomain[domain] == nil {
			domains = append(domains, domain)
		}
		byDomain[domain] = append(byDomain[domain], watched{m.WorkspaceID, state})
	}
	slices.SortStableFunc(domains, func(a, b string) int { return dueAt(byDomain[a]).Compare(dueAt(byDomain[b])) })
	return domains, byDomain
}

// dueAt is when the domain of these monitors is due a lookup: when the first of them is
func dueAt(group []watched) time.Time {
	first := group[0].state.NextLookupAt
	for _, w := range group[1:] {
		if w.state.NextLookupAt.Before(first) {
			first = w.state.NextLookupAt
		}
	}
	return first
}

// checkDomain looks the domain up when it is due, and sends the notifications that are due
func (s *ServiceImpl) checkDomain(ctx context.Context, domain string, group []watched, due bool) error {
	if due {
		if err := s.refresh(ctx, domain, group); err != nil {
			return err
		}
	}
	return s.notifyWorkspaces(ctx, domain, group)
}

// isDue is whether one of the monitors on a domain is due a lookup
func (s *ServiceImpl) isDue(group []watched) bool {
	return !s.now().Before(dueAt(group))
}

func (s *ServiceImpl) watchedMonitors(ctx context.Context) ([]*shared.Monitor, error) {
	var monitors []*shared.Monitor
	for page := 0; ; page++ {
		found, err := s.monitors.FindDomainExpiryPaginatedAnyWorkspace(ctx, page, monitorPageSize)
		if err != nil {
			return nil, fmt.Errorf("list the monitors whose domain is watched: %w", err)
		}
		monitors = append(monitors, found...)
		if len(found) < monitorPageSize {
			return monitors, nil
		}
	}
}

// answer is what one lookup said
type answer struct {
	expiresAt time.Time
	reason    Reason
}

// refresh looks the domain up once and stores the answer for every monitor on it, so that they
// always agree on the date
func (s *ServiceImpl) refresh(ctx context.Context, domain string, group []watched) error {
	found := answer{reason: ReasonNoDomain}
	if domain != "" {
		found = s.ask(ctx, domain)
		if err := ctx.Err(); err != nil {
			// The pass is ending: the lookup said nothing about the domain
			return err
		}
	}
	now := s.now()
	for _, w := range group {
		found.applyTo(w.state, now)
		if err := s.repository.Save(ctx, w.state); err != nil {
			return fmt.Errorf("store the state of domain %q: %w", domain, err)
		}
	}
	return nil
}

// applyTo brings the state up to date. A lookup without a date keeps the last one read.
func (a answer) applyTo(state *State, now time.Time) {
	state.Reason = a.reason
	state.NextLookupAt = now.Add(lookupEvery)
	if a.reason == ReasonFailed {
		state.NextLookupAt = now.Add(retryAfter)
	}
	if a.reason != ReasonNone {
		return
	}

	if state.ExpiresAt != nil && a.expiresAt.Sub(*state.ExpiresAt) > renewedBy {
		state.NotifiedDays = nil
	}
	state.ExpiresAt, state.CheckedAt = &a.expiresAt, &now
	// Look again soon after the expiry: it was renewed, or it did expire
	if after := a.expiresAt.Add(retryAfter); after.After(now) && after.Before(state.NextLookupAt) {
		state.NextLookupAt = after
	}
}

func (s *ServiceImpl) ask(ctx context.Context, domain string) answer {
	expiresAt, err := s.lookup.ExpiresAt(ctx, domain)
	switch {
	case err == nil:
		return answer{expiresAt: expiresAt}
	case errors.Is(err, errUnsupported):
		return answer{reason: ReasonUnsupported}
	case errors.Is(err, errNotFound):
		return answer{reason: ReasonNotFound}
	case errors.Is(err, errNoDate):
		return answer{reason: ReasonNoDate}
	default:
		s.logger.Warnw("Failed to look up when a domain expires", "domain", domain, "error", err)
		return answer{reason: ReasonFailed}
	}
}

// dueDays is the nearest of NotifyDays the domain is inside, or expired. It is false when it is
// inside none, and for a domain that is past the date last read when that was read before: it may
// have been renewed since, so nobody is told that it expired until a lookup says so.
func dueDays(state *State, now time.Time) (int, bool) {
	if !state.ExpiresAt.After(now) {
		return expired, state.CheckedAt != nil && !state.CheckedAt.Before(*state.ExpiresAt)
	}
	for _, days := range NotifyDays {
		if daysRemaining(*state.ExpiresAt, now) <= days {
			return days, true
		}
	}
	return 0, false
}

// notifyWorkspaces notifies each workspace that watches the domain on its own: a notification names
// the workspace's monitors only
func (s *ServiceImpl) notifyWorkspaces(ctx context.Context, domain string, group []watched) error {
	byWorkspace := map[workspaceid.ID][]*State{}
	for _, w := range group {
		if w.state.ExpiresAt != nil {
			byWorkspace[w.workspaceID] = append(byWorkspace[w.workspaceID], w.state)
		}
	}
	var failures []error
	for _, states := range byWorkspace {
		failures = append(failures, s.notify(ctx, domain, states))
	}
	return errors.Join(failures...)
}

// notify publishes the notification that is due for the domain, if one is, for the monitors of a
// workspace that watch it, and records it. A monitor that was notified for this day or a nearer one
// isn't again. A failed publish records nothing, so the next pass tries again.
func (s *ServiceImpl) notify(ctx context.Context, domain string, group []*State) error {
	now := s.now()
	event := Event{Domain: domain}
	var due []*State
	for _, state := range group {
		days, isDue := dueDays(state, now)
		if !isDue {
			continue
		}
		if state.NotifiedDays != nil && *state.NotifiedDays <= days {
			event.NotifiedMonitorIDs = append(event.NotifiedMonitorIDs, state.MonitorID)
			continue
		}
		state.NotifiedDays = &days
		due = append(due, state)
		event.MonitorIDs = append(event.MonitorIDs, state.MonitorID)
		event.ExpiresAt, event.DaysRemaining = *state.ExpiresAt, daysRemaining(*state.ExpiresAt, now)
	}
	if len(due) == 0 {
		return nil
	}
	if err := events.Publish(ctx, s.eventBus, DomainExpiry, event); err != nil {
		return fmt.Errorf("publish the expiry of domain %s: %w", domain, err)
	}
	s.logger.Infow("Notified that a domain expires", "domain", domain, "days", event.DaysRemaining, "monitors", len(due))
	var failures []error
	for _, state := range due {
		if err := s.repository.Save(ctx, state); err != nil {
			failures = append(failures, fmt.Errorf("record the notification for domain %s: %w", domain, err))
		}
	}
	return errors.Join(failures...)
}
