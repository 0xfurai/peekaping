package probeclient

import (
	"context"
	"fmt"
	"slices"
	"time"

	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/shared"
)

// Registry is the executors a probe was built with. executor.ExecutorRegistry is one.
type Registry interface {
	// GetExecutor returns the executor of a monitor type
	GetExecutor(monitorType string) (executor.Executor, bool)
	// Types lists the monitor types the registry has an executor for
	Types() []string
}

// Executors is what the probe's scheduler finds its executors in: the registry's, except that
// every type it can't run has one that reports the gap. A monitor of a type the probe has no
// executor for, or that the server judges itself (shared.ServerTypes), gets a Down result saying so, instead of no check at all.
type Executors struct {
	registry Registry
	without  []string
}

// NewExecutors wraps the registry. The types in without are ones the probe was built with and can't
// run as it is set up.
func NewExecutors(registry Registry, without ...string) *Executors {
	return &Executors{registry: registry, without: without}
}

// runs reports whether the probe may have a type of the registry
func (e *Executors) runs(monitorType string) bool {
	return !shared.IsServerType(monitorType) && !slices.Contains(e.without, monitorType)
}

// GetExecutor returns the executor of the monitor type. It never reports a type missing.
func (e *Executors) GetExecutor(monitorType string) (executor.Executor, bool) {
	if e.runs(monitorType) {
		if found, ok := e.registry.GetExecutor(monitorType); ok {
			return found, true
		}
	}
	return unsupported{monitorType: monitorType}, true
}

// SupportedTypes are the monitor types the probe runs, sorted: every type of the registry but
// the ones the server judges itself, push and manual, and the ones it isn't set up for.
// It is what hello tells the server.
func (e *Executors) SupportedTypes() []string {
	types := slices.DeleteFunc(slices.Clone(e.registry.Types()), func(t string) bool { return !e.runs(t) })
	slices.Sort(types)
	return types
}

// unsupported is the executor of a monitor type the probe doesn't run: its check is Down
type unsupported struct {
	monitorType string
}

func (u unsupported) Execute(_ context.Context, _ *executor.Monitor, _ *executor.Proxy) *executor.Result {
	now := time.Now().UTC()
	return executor.DownResult(u.err(), now, now)
}

func (u unsupported) Validate(string) error { return u.err() }

func (u unsupported) Unmarshal(string) (any, error) { return nil, u.err() }

func (u unsupported) err() error {
	return fmt.Errorf("monitor type %s not supported by this probe", u.monitorType)
}
