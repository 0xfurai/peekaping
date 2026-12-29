package supervisor

import (
	"context"
	"fmt"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/reporting"
	"runtime/debug"
	"time"
)

// isImportantForNotification and isImportantBeat have been moved to the ingester
// where all heartbeat processing logic now resides

// postProcessHeartbeat has been removed - all logic moved to the ingester
// This includes:
// - Getting previous heartbeat from database
// - Creating heartbeat with retry/pending logic
// - Determining if beat is important
// - Determining if notification should be sent
// - Managing down count
// - Storing heartbeat in database
// - Publishing events
// - Updating TLS info
// - Checking certificate expiry

// HandleMonitorTick processes a single monitor tick and returns the result.
// It does NOT save to the database - that's the ingester's job.
func (s *HealthCheckSupervisor) HandleMonitorTick(
	ctx context.Context,
	m *shared.Monitor,
	exec executor.Executor,
	proxyModel *shared.Proxy,
	isUnderMaintenance bool,
) *TickResult {
	// Use the maintenance status provided via queue payload (no database call)
	s.logger.Debugf("isUnderMaintenance for %s: %t", m.Name, isUnderMaintenance)

	if isUnderMaintenance {
		// If under maintenance, create a maintenance status heartbeat
		result := &executor.Result{
			Status:    shared.MonitorStatusMaintenance,
			Message:   "Monitor under maintenance",
			StartTime: time.Now(),
			EndTime:   time.Now(),
		}
		ping := int(result.EndTime.Sub(result.StartTime).Milliseconds())
		return &TickResult{
			ExecutionResult:    result,
			Monitor:            m,
			PingMs:             ping,
			IsUnderMaintenance: true,
		}
	}

	// A type that runs only so many checks at the same time waits for a slot, or skips this tick. The
	// wait comes before the check's own timeout starts.
	release, ok := s.waitForSlot(ctx, m, exec)
	if !ok {
		return nil
	}
	defer release()

	// So does the wait for the check's turn on its target hosts, with CHECKS_PER_HOST_PER_MINUTE set.
	// It is the last one: a wait after it would undo the space between the checks to a host.
	if !s.waitForHostTurn(ctx, m) {
		return nil
	}

	callCtx, cCancel := context.WithTimeout(
		ctx,
		time.Duration(m.Timeout)*time.Second,
	)
	defer cCancel()

	// Execute the health check
	result := s.executeWithDeadline(callCtx, m, exec, proxyModel)
	if result == nil {
		return nil
	}

	return &TickResult{
		ExecutionResult:    result,
		Monitor:            m,
		PingMs:             responseTimeMs(result),
		IsUnderMaintenance: false,
	}
}

// responseTimeMs is the response time of a check's result in milliseconds: the one the check
// measured, or else how long the check took
func responseTimeMs(result *executor.Result) int {
	if result.ResponseTime > 0 {
		return int(result.ResponseTime.Milliseconds())
	}
	return int(result.EndTime.Sub(result.StartTime).Milliseconds())
}

// maxHostWait is the longest a check waits for its turn on a host
const maxHostWait = 5 * time.Second

// waitForHostTurn takes the monitor's turn on each host its check dials, and waits for it. It reports
// false when the check must not run: its turn is further away than it may wait (a quarter of its
// interval, at most maxHostWait), or it was cancelled while it waited. A skipped tick holds no check
// slot, makes no heartbeat and takes no turn, so the monitor is checked again on its next tick. A
// monitor that dials no host, a push monitor among them, is never limited.
func (s *HealthCheckSupervisor) waitForHostTurn(ctx context.Context, m *shared.Monitor) bool {
	if !s.spacer.Enabled() {
		return true
	}
	hosts := s.execRegistry.Targets(m.Type, m.Config)
	if len(hosts) == 0 {
		return true
	}

	maxWait := maxHostWait
	if m.Interval > 0 {
		maxWait = min(maxWait, time.Duration(m.Interval)*time.Second/4)
	}
	turn := s.spacer.Reserve(hosts, maxWait)
	if turn.Denied {
		s.logger.Debugw("Check skipped: its target host is at the checks-per-host limit",
			"monitor_id", m.ID,
			"monitor_type", m.Type,
			"host", turn.Host,
			"checks_per_host_per_minute", s.spacer.PerMinute())
		if turn.ReportSkipped > 0 {
			s.logger.Infow("Checks skipped: their target host is at the CHECKS_PER_HOST_PER_MINUTE limit",
				"host", turn.Host,
				"skipped", turn.ReportSkipped,
				"checks_per_host_per_minute", s.spacer.PerMinute())
		}
		return false
	}
	if err := s.spacer.Wait(ctx, turn); err != nil {
		s.logger.Debugw("Check cancelled while it waited for its turn on its target host",
			"monitor_id", m.ID, "error", err)
		return false
	}
	return true
}

// waitForSlot takes a slot of an executor that has only so many (executor.SlotWaiter). It reports
// false when the check must not run: no slot came free within the monitor's interval, or the check
// was cancelled while it waited. As with waitForHostTurn, that tick makes no heartbeat.
func (s *HealthCheckSupervisor) waitForSlot(ctx context.Context, m *shared.Monitor, exec executor.Executor) (release func(), ok bool) {
	waiter, limited := exec.(executor.SlotWaiter)
	if !limited {
		return func() {}, true
	}
	waitCtx, cancel := context.WithTimeout(ctx, time.Duration(m.Interval)*time.Second)
	defer cancel()
	release, err := waiter.WaitForSlot(waitCtx)
	if err == nil {
		return release, true
	}
	if ctx.Err() == nil {
		s.logger.Warnw("Check skipped: too many checks of its type are running",
			"monitor_id", m.ID,
			"monitor_type", m.Type,
			"waited_seconds", m.Interval)
	}
	return nil, false
}

// ExecutorGrace is how long an executor may keep running after the check
// timeout before the check is reported DOWN without waiting for it.
const ExecutorGrace = 2 * time.Second

// executeWithDeadline bounds a check by ctx even when the executor ignores it,
// so the caller always gets a result shortly after the check timeout.
func (s *HealthCheckSupervisor) executeWithDeadline(
	ctx context.Context,
	m *shared.Monitor,
	exec executor.Executor,
	proxyModel *shared.Proxy,
) *executor.Result {
	startTime := time.Now()
	done := make(chan *executor.Result, 1)
	go func() {
		// A panic in this goroutine would stop the process, so it is recovered here
		defer func() {
			if r := recover(); r != nil {
				stack := debug.Stack()
				s.logger.Errorw("Health check executor panicked",
					"monitor_id", m.ID,
					"monitor_type", m.Type,
					"panic", r,
					"stack", string(stack))
				reporting.CapturePanic("executor", r, stack)
				done <- executor.DownResult(fmt.Errorf("check failed with an internal error: %v", r), startTime, time.Now())
			}
		}()
		done <- exec.Execute(ctx, m, proxyModel)
	}()

	select {
	case result := <-done:
		return result
	case <-ctx.Done():
	}

	// Executors that honor ctx return right after it expires, with their own message.
	select {
	case result := <-done:
		return result
	case <-time.After(ExecutorGrace):
		return executor.DownResult(
			fmt.Errorf("check did not finish within the %ds timeout", m.Timeout),
			startTime,
			time.Now(),
		)
	}
}
