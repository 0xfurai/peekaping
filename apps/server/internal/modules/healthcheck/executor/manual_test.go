package executor

import (
	"context"
	"testing"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestManualExecutor_Execute_ReportsTheStatusThatWasSet(t *testing.T) {
	for _, tc := range []struct {
		config  string
		status  shared.MonitorStatus
		message string
	}{
		{`{"status": "up"}`, shared.MonitorStatusUp, "Set to Up by hand"},
		{`{"status": "down"}`, shared.MonitorStatusDown, "Set to Down by hand"},
	} {
		result := NewManualExecutor(zap.NewNop().Sugar()).Execute(context.Background(), &Monitor{Type: "manual", Config: tc.config}, nil)

		assert.Equal(t, tc.status, result.Status, tc.config)
		assert.Equal(t, tc.message, result.Message)
		assert.Equal(t, result.StartTime, result.EndTime, "there is no response time")
	}
}

// A status nobody set is never recorded as healthy
func TestManualExecutor_Execute_AConfigItCantReadIsDown(t *testing.T) {
	for _, config := range []string{``, `{}`, `{"status": "sideways"}`} {
		result := NewManualExecutor(zap.NewNop().Sugar()).Execute(context.Background(), &Monitor{Type: "manual", Config: config}, nil)

		assert.Equal(t, shared.MonitorStatusDown, result.Status, config)
	}
}

func TestManualExecutor_Validate(t *testing.T) {
	executor := NewManualExecutor(zap.NewNop().Sugar())

	assert.NoError(t, executor.Validate(`{"status": "up"}`))
	assert.NoError(t, executor.Validate(`{"status": "down"}`))
	for _, invalid := range []string{`{}`, `{"status": ""}`, `{"status": "pending"}`, `{"status": 1}`, `{"status": "up", "x": 1}`} {
		assert.Error(t, executor.Validate(invalid), invalid)
	}
}
