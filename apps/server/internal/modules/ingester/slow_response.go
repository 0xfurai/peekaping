package ingester

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"peekaping/internal/modules/events"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/stats"

	"github.com/uptrace/bun"
)

const (
	// MinBaselineSamples is the minimum number of Up checks with response times in the last 24h
	// before baseline slow-response alerting can trigger, preventing false alarms on new monitors.
	MinBaselineSamples = 10
	// BaselineWindow is the lookback window used to compute a monitor's usual average response time.
	BaselineWindow = 24 * time.Hour
)

// SlowResponseState tracks consecutive slow Up checks and alert status for one (monitor, probe).
type SlowResponseState struct {
	MonitorID        string
	ProbeID          string
	ConsecutiveCount int
	Alerting         bool
	LastPingMs       int
	ThresholdMs      int
	UpdatedAt        time.Time
}

// SlowResponseStore persists per-(monitor, probe) slow response tracking state.
type SlowResponseStore interface {
	Get(ctx context.Context, monitorID, probeID string) (*SlowResponseState, error)
	Upsert(ctx context.Context, state *SlowResponseState) error
	Reset(ctx context.Context, monitorID, probeID string) error
}

// BaselineStatsReader reads historical response time summaries for baseline slow-response alerts.
type BaselineStatsReader interface {
	Summarize(ctx context.Context, monitorID, probeID string, since, until time.Time) (*stats.Stats, error)
}

// ServiceOption configures optional dependencies on ingester.ServiceImpl.
type ServiceOption func(*ServiceImpl)

// WithSlowResponse enables slow response time detection using store and baselineStats.
func WithSlowResponse(store SlowResponseStore, baselineStats BaselineStatsReader) ServiceOption {
	return func(s *ServiceImpl) {
		s.slowResponseStore = store
		s.baselineStats = baselineStats
	}
}

type slowResponseSQLModel struct {
	bun.BaseModel `bun:"table:monitor_slow_response_states,alias:msrs"`

	MonitorID        string    `bun:"monitor_id,pk"`
	ProbeID          string    `bun:"probe_id,pk"`
	ConsecutiveCount int       `bun:"consecutive_count,notnull"`
	Alerting         bool      `bun:"alerting,notnull"`
	LastPingMs       int       `bun:"last_ping_ms,notnull"`
	ThresholdMs      int       `bun:"threshold_ms,notnull"`
	UpdatedAt        time.Time `bun:"updated_at,notnull"`
}

// SQLSlowResponseStore stores slow response alert state in monitor_slow_response_states.
type SQLSlowResponseStore struct {
	db *bun.DB
}

func NewSQLSlowResponseStore(db *bun.DB) SlowResponseStore {
	if db == nil {
		return nil
	}
	return &SQLSlowResponseStore{db: db}
}

func (r *SQLSlowResponseStore) Get(ctx context.Context, monitorID, probeID string) (*SlowResponseState, error) {
	sm := new(slowResponseSQLModel)
	err := r.db.NewSelect().
		Model(sm).
		Where("monitor_id = ? AND probe_id = ?", monitorID, probeID).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &SlowResponseState{
		MonitorID:        sm.MonitorID,
		ProbeID:          sm.ProbeID,
		ConsecutiveCount: sm.ConsecutiveCount,
		Alerting:         sm.Alerting,
		LastPingMs:       sm.LastPingMs,
		ThresholdMs:      sm.ThresholdMs,
		UpdatedAt:        sm.UpdatedAt,
	}, nil
}

func (r *SQLSlowResponseStore) Upsert(ctx context.Context, state *SlowResponseState) error {
	sm := &slowResponseSQLModel{
		MonitorID:        state.MonitorID,
		ProbeID:          state.ProbeID,
		ConsecutiveCount: state.ConsecutiveCount,
		Alerting:         state.Alerting,
		LastPingMs:       state.LastPingMs,
		ThresholdMs:      state.ThresholdMs,
		UpdatedAt:        state.UpdatedAt.UTC(),
	}
	_, err := r.db.NewInsert().
		Model(sm).
		On("CONFLICT (monitor_id, probe_id) DO UPDATE").
		Set("consecutive_count = EXCLUDED.consecutive_count").
		Set("alerting = EXCLUDED.alerting").
		Set("last_ping_ms = EXCLUDED.last_ping_ms").
		Set("threshold_ms = EXCLUDED.threshold_ms").
		Set("updated_at = EXCLUDED.updated_at").
		Exec(ctx)
	return err
}

func (r *SQLSlowResponseStore) Reset(ctx context.Context, monitorID, probeID string) error {
	_, err := r.db.NewDelete().
		Model((*slowResponseSQLModel)(nil)).
		Where("monitor_id = ? AND probe_id = ?", monitorID, probeID).
		Exec(ctx)
	return err
}

// prepareSlowResponseBaseline reads the 24h baseline summary before the current heartbeat is
// stored so the current check does not skew its own baseline.
func (s *ServiceImpl) prepareSlowResponseBaseline(ctx context.Context, r *Result, probeID string, storedStatus shared.MonitorStatus) *stats.Stats {
	if s.slowResponseStore == nil || s.baselineStats == nil {
		return nil
	}
	if r.MonitorSlowResponseMode != shared.SlowResponseModeBaseline || storedStatus != shared.MonitorStatusUp {
		return nil
	}
	until := r.StartTime
	if until.IsZero() {
		until = time.Now().UTC()
	}
	summary, err := s.baselineStats.Summarize(ctx, r.MonitorID, probeID, until.Add(-BaselineWindow), until)
	if err != nil {
		s.logger.Warnw("Failed to read 24h baseline stats for slow response check",
			"monitor_id", r.MonitorID,
			"probe_id", probeID,
			"error", err,
		)
		return nil
	}
	return summary
}

func isSlowResponseEnabled(mode shared.SlowResponseMode) bool {
	return mode != "" && mode != shared.SlowResponseModeOff
}

func wasPreviousBeatUp(previousBeat *heartbeat.Model) bool {
	return previousBeat != nil && previousBeat.Status == shared.MonitorStatusUp
}

// evaluateSlowResponse updates the per-(monitor, probe) slow response state and publishes a
// SlowResponse or SlowResponseRecovered event when the state transitions.
func (s *ServiceImpl) evaluateSlowResponse(ctx context.Context, r *Result, probeID string, storedStatus shared.MonitorStatus, previousBeat *heartbeat.Model, baseline *stats.Stats) {
	// Do zero database work when slow response alerting is disabled.
	if s.slowResponseStore == nil || !isSlowResponseEnabled(r.MonitorSlowResponseMode) {
		return
	}

	// Any non-Up check (Down, Pending, Maintenance) resets slow tracking so a subsequent Up
	// starts fresh and never emits a spurious latency recovery right after an outage recovery.
	// Only touch the database on the transition out of Up, when a state row can exist.
	if storedStatus != shared.MonitorStatusUp {
		if wasPreviousBeatUp(previousBeat) {
			s.resetSlowResponseState(ctx, r.MonitorID, probeID)
		}
		return
	}

	thresholdMs, baselineAvgMs, ok := computeSlowThreshold(r, baseline)
	if !ok {
		s.clearPendingSlowStreak(ctx, r.MonitorID, probeID)
		return
	}

	state, ok := s.loadSlowResponseState(ctx, r.MonitorID, probeID)
	if !ok {
		return
	}

	eventTime := r.StartTime
	if eventTime.IsZero() {
		eventTime = time.Now().UTC()
	}

	if r.PingMs > thresholdMs {
		s.recordSlowCheck(ctx, r, probeID, state, thresholdMs, baselineAvgMs, eventTime)
		return
	}
	s.recordNormalCheck(ctx, r, probeID, state, thresholdMs, baselineAvgMs, eventTime)
}

func (s *ServiceImpl) clearPendingSlowStreak(ctx context.Context, monitorID, probeID string) {
	state, err := s.slowResponseStore.Get(ctx, monitorID, probeID)
	if err != nil || state == nil || state.Alerting || state.ConsecutiveCount == 0 {
		return
	}
	state.ConsecutiveCount = 0
	s.saveSlowResponseState(ctx, state, "Failed to clear slow response streak")
}

func (s *ServiceImpl) saveSlowResponseState(ctx context.Context, state *SlowResponseState, errMsg string) {
	if err := s.slowResponseStore.Upsert(ctx, state); err != nil {
		s.logger.Warnw(errMsg,
			"monitor_id", state.MonitorID,
			"probe_id", state.ProbeID,
			"error", err,
		)
	}
}

func (s *ServiceImpl) resetSlowResponseState(ctx context.Context, monitorID, probeID string) {
	if err := s.slowResponseStore.Reset(ctx, monitorID, probeID); err != nil {
		s.logger.Warnw("Failed to reset slow response state",
			"monitor_id", monitorID,
			"probe_id", probeID,
			"error", err,
		)
	}
}

func (s *ServiceImpl) loadSlowResponseState(ctx context.Context, monitorID, probeID string) (*SlowResponseState, bool) {
	state, err := s.slowResponseStore.Get(ctx, monitorID, probeID)
	if err != nil {
		s.logger.Warnw("Failed to read slow response state",
			"monitor_id", monitorID,
			"probe_id", probeID,
			"error", err,
		)
		return nil, false
	}
	if state == nil {
		state = &SlowResponseState{MonitorID: monitorID, ProbeID: probeID}
	}
	return state, true
}

func buildSlowResponseEvent(r *Result, probeID string, thresholdMs int, baselineAvgMs *float64, consecutiveCount int, eventTime time.Time) shared.SlowResponseEvent {
	return shared.SlowResponseEvent{
		MonitorID:        r.MonitorID,
		MonitorName:      r.MonitorName,
		ProbeID:          probeID,
		Mode:             r.MonitorSlowResponseMode,
		PingMs:           r.PingMs,
		ThresholdMs:      thresholdMs,
		BaselineAvgMs:    baselineAvgMs,
		Multiplier:       r.MonitorSlowResponseMultiplier,
		ConsecutiveCount: consecutiveCount,
		Time:             eventTime,
	}
}

func (s *ServiceImpl) recordSlowCheck(ctx context.Context, r *Result, probeID string, state *SlowResponseState, thresholdMs int, baselineAvgMs *float64, eventTime time.Time) {
	required := r.MonitorSlowResponseConsecutive
	if required < 1 {
		required = shared.DefaultSlowResponseConsecutive
	}

	state.ConsecutiveCount++
	state.LastPingMs = r.PingMs
	state.ThresholdMs = thresholdMs
	state.UpdatedAt = eventTime

	if !state.Alerting && state.ConsecutiveCount >= required {
		event := buildSlowResponseEvent(r, probeID, thresholdMs, baselineAvgMs, state.ConsecutiveCount, eventTime)
		if !s.publishSlowResponse(ctx, events.SlowResponse, event) {
			// Leave Alerting=false when publish fails so the next slow check retries.
			s.saveSlowResponseState(ctx, state, "Failed to save slow response state")
			return
		}
		state.Alerting = true
	}
	s.saveSlowResponseState(ctx, state, "Failed to save slow response state")
}

func (s *ServiceImpl) recordNormalCheck(ctx context.Context, r *Result, probeID string, state *SlowResponseState, thresholdMs int, baselineAvgMs *float64, eventTime time.Time) {
	if !state.Alerting && state.ConsecutiveCount == 0 {
		return
	}

	if state.Alerting {
		event := buildSlowResponseEvent(r, probeID, thresholdMs, baselineAvgMs, 0, eventTime)
		if !s.publishSlowResponse(ctx, events.SlowResponseRecovered, event) {
			// Keep Alerting=true so the next normal check retries the recovery notification.
			return
		}
		state.Alerting = false
	}

	state.ConsecutiveCount = 0
	state.LastPingMs = r.PingMs
	state.ThresholdMs = thresholdMs
	state.UpdatedAt = eventTime
	s.saveSlowResponseState(ctx, state, "Failed to save recovered slow response state")
}

func computeFixedSlowThreshold(r *Result) (int, bool) {
	if r.MonitorSlowResponseThresholdMs == nil || *r.MonitorSlowResponseThresholdMs < 1 {
		return 0, false
	}
	return *r.MonitorSlowResponseThresholdMs, true
}

func computeBaselineSlowThreshold(r *Result, baseline *stats.Stats) (int, *float64, bool) {
	if r.MonitorSlowResponseMultiplier == nil || *r.MonitorSlowResponseMultiplier <= 1.0 {
		return 0, nil, false
	}
	if baseline == nil || baseline.AvgPing == nil || baseline.PingCount < MinBaselineSamples || *baseline.AvgPing <= 0 {
		return 0, nil, false
	}
	avg := *baseline.AvgPing
	// Limited before the conversion, which a product out of an int's range has no defined result for
	dynamic := int(math.Min(math.Round(avg**r.MonitorSlowResponseMultiplier), math.MaxInt32))
	minMs := 0
	if r.MonitorSlowResponseMinMs == nil {
		minMs = shared.DefaultSlowResponseMinMs
	} else if *r.MonitorSlowResponseMinMs > 0 {
		minMs = *r.MonitorSlowResponseMinMs
	}
	effective := max(dynamic, minMs, 1)
	return effective, &avg, true
}

// computeSlowThreshold calculates the effective threshold in milliseconds for the result.
// Returns ok=false when the monitor's settings or historical baseline are not sufficient to evaluate.
func computeSlowThreshold(r *Result, baseline *stats.Stats) (thresholdMs int, baselineAvgMs *float64, ok bool) {
	switch r.MonitorSlowResponseMode {
	case shared.SlowResponseModeFixed:
		threshold, valid := computeFixedSlowThreshold(r)
		return threshold, nil, valid
	case shared.SlowResponseModeBaseline:
		return computeBaselineSlowThreshold(r, baseline)
	default:
		return 0, nil, false
	}
}

func (s *ServiceImpl) publishSlowResponse(ctx context.Context, topic events.Topic[shared.SlowResponseEvent], event shared.SlowResponseEvent) bool {
	if err := events.Publish(ctx, s.eventBus, topic, event); err != nil {
		s.logger.Errorw("Failed to publish slow response event",
			"topic", topic.Name(),
			"monitor_id", event.MonitorID,
			"probe_id", event.ProbeID,
			"error", err,
		)
		return false
	}
	return true
}
