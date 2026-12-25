package executor

import (
	"context"
	"peekaping/internal/modules/shared"
	"time"

	"go.uber.org/zap"
)

type ManualConfig struct {
	Status string `json:"status" validate:"required,oneof=up down" example:"up"`
}

// ManualExecutor reports the status a person set. It connects to nothing.
type ManualExecutor struct {
	logger *zap.SugaredLogger
}

func NewManualExecutor(logger *zap.SugaredLogger) *ManualExecutor {
	return &ManualExecutor{logger: logger}
}

func (s *ManualExecutor) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[ManualConfig](configJSON)
}

func (s *ManualExecutor) Validate(configJSON string) error {
	cfg, err := GenericUnmarshal[ManualConfig](configJSON)
	if err != nil {
		return err
	}
	return GenericValidator(cfg)
}

func (s *ManualExecutor) Execute(ctx context.Context, m *Monitor, proxyModel *Proxy) *Result {
	now := time.Now()
	cfg, err := GenericUnmarshal[ManualConfig](m.Config)
	if err == nil {
		err = GenericValidator(cfg)
	}
	if err != nil {
		return DownResult(err, now, now)
	}

	result := &Result{Status: shared.MonitorStatusUp, Message: "Set to Up by hand", StartTime: now, EndTime: now}
	if cfg.Status == "down" {
		result.Status, result.Message = shared.MonitorStatusDown, "Set to Down by hand"
	}
	return result
}
