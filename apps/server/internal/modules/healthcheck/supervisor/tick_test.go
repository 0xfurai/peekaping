package supervisor

import (
	"context"
	"testing"
	"time"

	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// stubExecutor returns result after delay, or once ctx is done if honorCtx is set.
type stubExecutor struct {
	delay    time.Duration
	honorCtx bool
	panics   bool
	result   *executor.Result
}

func (e *stubExecutor) Execute(ctx context.Context, _ *shared.Monitor, _ *executor.Proxy) *executor.Result {
	if e.panics {
		panic("executor bug")
	}
	if e.honorCtx {
		select {
		case <-time.After(e.delay):
		case <-ctx.Done():
		}
	} else {
		time.Sleep(e.delay)
	}
	return e.result
}

func (e *stubExecutor) Validate(string) error         { return nil }
func (e *stubExecutor) Unmarshal(string) (any, error) { return nil, nil }

func TestHandleMonitorTickDeadline(t *testing.T) {
	supervisor := NewHealthCheck(nil, nil, zap.NewNop().Sugar())
	m := &shared.Monitor{ID: "mon-1", Name: "Test", Timeout: 1}
	executorResult := &executor.Result{Status: shared.MonitorStatusDown, Message: "executor message"}

	t.Run("returns the executor result when it finishes in time", func(t *testing.T) {
		up := &executor.Result{Status: shared.MonitorStatusUp, Message: "ok"}
		tick := supervisor.HandleMonitorTick(context.Background(), m, &stubExecutor{result: up}, nil, false)
		require.NotNil(t, tick)
		assert.Equal(t, up, tick.ExecutionResult)
	})

	t.Run("reports the response time the executor measured", func(t *testing.T) {
		start := time.Now()
		rtt := &executor.Result{
			Status:       shared.MonitorStatusUp,
			StartTime:    start,
			EndTime:      start.Add(80 * time.Millisecond),
			ResponseTime: 3 * time.Millisecond,
		}
		tick := supervisor.HandleMonitorTick(context.Background(), m, &stubExecutor{result: rtt}, nil, false)
		require.NotNil(t, tick)
		assert.Equal(t, 3, tick.PingMs)
	})

	t.Run("reports how long the check took when the executor measured no response time", func(t *testing.T) {
		start := time.Now()
		up := &executor.Result{Status: shared.MonitorStatusUp, StartTime: start, EndTime: start.Add(80 * time.Millisecond)}
		tick := supervisor.HandleMonitorTick(context.Background(), m, &stubExecutor{result: up}, nil, false)
		require.NotNil(t, tick)
		assert.Equal(t, 80, tick.PingMs)
	})

	t.Run("keeps the executor's own message when it honors the timeout", func(t *testing.T) {
		exec := &stubExecutor{delay: time.Minute, honorCtx: true, result: executorResult}
		tick := supervisor.HandleMonitorTick(context.Background(), m, exec, nil, false)
		require.NotNil(t, tick)
		assert.Equal(t, "executor message", tick.ExecutionResult.Message)
	})

	t.Run("reports DOWN when the executor ignores the timeout", func(t *testing.T) {
		exec := &stubExecutor{delay: time.Minute, result: &executor.Result{Status: shared.MonitorStatusUp}}

		start := time.Now()
		tick := supervisor.HandleMonitorTick(context.Background(), m, exec, nil, false)
		elapsed := time.Since(start)

		require.NotNil(t, tick)
		assert.Equal(t, shared.MonitorStatusDown, tick.ExecutionResult.Status)
		assert.Contains(t, tick.ExecutionResult.Message, "did not finish within the 1s timeout")
		assert.Less(t, elapsed, time.Second+ExecutorGrace+time.Second)
	})

	t.Run("reports DOWN instead of crashing when the executor panics", func(t *testing.T) {
		tick := supervisor.HandleMonitorTick(context.Background(), m, &stubExecutor{panics: true}, nil, false)

		require.NotNil(t, tick)
		assert.Equal(t, shared.MonitorStatusDown, tick.ExecutionResult.Status)
		assert.Contains(t, tick.ExecutionResult.Message, "executor bug")
	})
}

// slotExecutor runs one check at a time
type slotExecutor struct {
	stubExecutor
	slot chan struct{}
}

func (e *slotExecutor) WaitForSlot(ctx context.Context) (func(), error) {
	select {
	case e.slot <- struct{}{}:
		return func() { <-e.slot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestHandleMonitorTick_WaitsForASlotOfAnExecutorThatHasOnlySoMany(t *testing.T) {
	s := NewHealthCheck(nil, nil, zap.NewNop().Sugar())
	exec := &slotExecutor{stubExecutor: *upExecutor(), slot: make(chan struct{}, 1)}
	m := &shared.Monitor{ID: "m", Name: "m", Type: "browser", Interval: 1, Timeout: 1}

	require.NotNil(t, s.HandleMonitorTick(context.Background(), m, exec, nil, false))
	assert.Empty(t, exec.slot, "the check gave its slot back")

	exec.slot <- struct{}{}
	assert.Nil(t, s.HandleMonitorTick(context.Background(), m, exec, nil, false),
		"with no slot for a whole interval the tick is skipped, and the monitor is not Down for it")
}
