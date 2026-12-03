package badge

import (
	"context"
	"testing"

	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/stats"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// A monitor of a type the install turns off (DISABLED_MONITOR_TYPES) is not checked, so a badge
// treats it as it treats a paused monitor (PP-401).
func TestServiceImpl_TypeDisabledMonitorIsTreatedAsPaused(t *testing.T) {
	ctx := context.Background()
	monitorID := "monitor123"
	typeDisabled := &shared.Monitor{ID: monitorID, Name: "Test Monitor", Status: shared.MonitorStatusUp, Active: true, TypeDisabled: true}
	paused := &shared.Monitor{ID: monitorID, Name: "Test Monitor", Status: shared.MonitorStatusUp, Active: false}
	enabled := &shared.Monitor{ID: monitorID, Name: "Test Monitor", Status: shared.MonitorStatusUp, Active: true}

	t.Run("status badge reads Paused, as for a paused monitor", func(t *testing.T) {
		for name, monitor := range map[string]*shared.Monitor{"type disabled": typeDisabled, "paused": paused} {
			service, mockMonitorService, _, _, _, _ := setupBadgeService()
			mockMonitorService.On("FindByIDAnyWorkspace", ctx, monitorID).Return(monitor, nil)

			result, err := service.GenerateStatusBadge(ctx, monitorID, DefaultBadgeOptions())

			assert.NoError(t, err, name)
			assertBadge(t, result, "status: Paused", "#9f9f9f")
		}
	})

	t.Run("status badge of an active monitor of an enabled type is unchanged", func(t *testing.T) {
		service, mockMonitorService, _, _, _, _ := setupBadgeService()
		mockMonitorService.On("FindByIDAnyWorkspace", ctx, monitorID).Return(enabled, nil)

		result, err := service.GenerateStatusBadge(ctx, monitorID, DefaultBadgeOptions())

		assert.NoError(t, err)
		assertBadge(t, result, "status: Up", "#4c1")
	})

	t.Run("badge data is not active, as for a paused monitor", func(t *testing.T) {
		for name, monitor := range map[string]*shared.Monitor{"type disabled": typeDisabled, "paused": paused} {
			service, mockMonitorService, mockHeartbeatService, mockStatsService, mockTLSInfoService, _ := setupBadgeService()
			mockMonitorService.On("FindByIDAnyWorkspace", ctx, monitorID).Return(monitor, nil)
			mockStatsService.On("Summarize", ctx, monitorID, "", mock.Anything, mock.Anything).Return(&stats.Stats{}, nil)
			mockHeartbeatService.On("FindByMonitorIDPaginated", ctx, monitorID, 1, 0, (*bool)(nil), true).Return([]*heartbeat.Model{}, nil)
			mockTLSInfoService.On("GetTLSInfo", ctx, monitorID).Return(nil, nil)

			result, err := service.GetMonitorBadgeData(ctx, monitorID)

			assert.NoError(t, err, name)
			assert.False(t, result.Active, name)
		}
	})

	t.Run("monitor is not public, as a paused one is not", func(t *testing.T) {
		for name, monitor := range map[string]*shared.Monitor{"type disabled": typeDisabled, "paused": paused} {
			service, mockMonitorService, _, _, _, mockStatusPageService := setupBadgeService()
			mockMonitorService.On("FindByIDAnyWorkspace", ctx, monitorID).Return(monitor, nil)

			result, err := service.IsMonitorPublic(ctx, monitorID)

			assert.NoError(t, err, name)
			assert.False(t, result, name)
			mockStatusPageService.AssertNotCalled(t, "IsMonitorPublishedAnyWorkspace", mock.Anything, mock.Anything)
		}
	})
}
