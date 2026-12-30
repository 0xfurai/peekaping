package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"peekaping/internal/config"
	"peekaping/internal/dbtx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/events"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor_notification"
	"peekaping/internal/modules/monitor_tag"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/stats"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/utils"
	"slices"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Service works on monitors, which belong to a workspace (docs/adr/0005 section 3).
//
// A method that serves a workspace's request takes the workspace right after the context, and
// answers ErrMonitorNotFound for a monitor of another workspace. A method whose name ends in
// AnyWorkspace works across workspaces, for the paths that run for the whole install.
type Service interface {
	// Create makes the monitor in the workspace, whatever workspace the monitor says
	Create(ctx context.Context, workspaceID workspace.ID, monitor *CreateUpdateDto) (*Model, error)
	// CreateWithoutEvent is Create with the same checks and links that publishes nothing, for a
	// caller that makes monitors inside a transaction of its own (dbtx): it calls PublishCreated
	// once that has committed, since an event for a monitor that is rolled back would be a lie.
	CreateWithoutEvent(ctx context.Context, workspaceID workspace.ID, monitor *CreateUpdateDto) (*Model, error)
	// PublishCreated publishes a monitor-created event for each monitor, so that the scheduler and
	// the probes pick them up
	PublishCreated(ctx context.Context, monitors []*Model)
	// TypeDisabled is whether the install turns the monitor type off (DISABLED_MONITOR_TYPES)
	TypeDisabled(monitorType string) bool
	// PushTokenTaken is whether a monitor of any workspace has the push token: push tokens are
	// unique across the install
	PushTokenTaken(ctx context.Context, pushToken string) (bool, error)
	FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error)
	// FindByIDAnyWorkspace is for a path that loads the monitor it was told about, whatever its
	// workspace: a notification, a public status page, a badge, the probe protocol. The AnyWorkspace
	// reads (but FindAllAnyWorkspace) serve the checks, so a check interval or retry interval stored
	// below the minimum reads as the minimum there: MIN_CHECK_INTERVAL (PP-159), or the workspace's
	// limit when that is stricter (PP-160).
	FindByIDAnyWorkspace(ctx context.Context, id string) (*Model, error)
	FindByIDs(ctx context.Context, workspaceID workspace.ID, ids []string) ([]*Model, error)
	FindByIDsAnyWorkspace(ctx context.Context, ids []string) ([]*Model, error)
	FindAll(ctx context.Context, workspaceID workspace.ID, page int, limit int, q string, active *bool, status *int, tagIds []string, monitorType string) ([]*Model, error)
	// FindAllInGroup is FindAll of the monitors directly in a group, or of the ungrouped ones when
	// groupID is empty, ordered by position and then newest first
	FindAllInGroup(ctx context.Context, workspaceID workspace.ID, groupID string, page int, limit int, q string, active *bool, status *int, tagIds []string, monitorType string) ([]*Model, error)
	// FindAllAnyWorkspace returns a page of every monitor of the install, paused ones included
	FindAllAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error)
	FindActiveAnyWorkspace(ctx context.Context) ([]*Model, error)
	FindActivePaginatedAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error)
	// FindActiveByProbeAnyWorkspace returns a page of the active monitors the probe runs. A probe
	// belongs to the install, so it runs the monitors of every workspace.
	FindActiveByProbeAnyWorkspace(ctx context.Context, probeID string, page int, limit int) ([]*Model, error)
	UpdateFull(ctx context.Context, workspaceID workspace.ID, id string, monitor *CreateUpdateDto) (*Model, error)
	UpdatePartial(ctx context.Context, workspaceID workspace.ID, id string, monitor *PartialUpdateDto, noPublish bool) (*Model, error)
	// UpdatePartialAnyWorkspace is UpdatePartial for a background job that knows the monitor by its
	// id alone, such as the one that stores a status change
	UpdatePartialAnyWorkspace(ctx context.Context, id string, monitor *PartialUpdateDto, noPublish bool) (*Model, error)
	Delete(ctx context.Context, workspaceID workspace.ID, id string) error
	// Move puts the monitor in a group, or in none, next to a monitor there, without saving any
	Move(ctx context.Context, workspaceID workspace.ID, id string, move *MoveDto) (*Model, error)
	ValidateMonitorConfig(monitorType string, configJSON string) error
	// MinCheckInterval is the smallest interval and retry interval, in seconds, that a write to the
	// workspace may set: the stricter of MIN_CHECK_INTERVAL and the workspace's own limit, and never
	// below the DTOs' 20, which the service leaves to them
	MinCheckInterval(ctx context.Context, workspaceID workspace.ID) (int, error)

	// GetHeartbeats, GetStatPoints and GetUptimeStats load the monitor in the workspace first, and
	// answer ErrMonitorNotFound when it isn't there. The heartbeats and stats are then read by the
	// monitor's id.
	GetHeartbeats(ctx context.Context, workspaceID workspace.ID, id, probeID string, limit, page int, important *bool, reverse bool) ([]*heartbeat.Model, error)
	// GetHeartbeatsAnyWorkspace is for a public status page, which shows the monitors published on
	// it whatever their workspace
	GetHeartbeatsAnyWorkspace(ctx context.Context, id, probeID string, limit, page int, important *bool, reverse bool) ([]*heartbeat.Model, error)

	// RemoveProxyReference clears the proxy from the workspace's monitors that use it, and returns
	// the monitors it changed as they are stored now. It runs in the transaction ctx carries, if
	// any (dbtx), and publishes nothing: the caller calls PublishUpdated once its transaction has
	// committed, since an event for a change that is rolled back would be a lie.
	RemoveProxyReference(ctx context.Context, workspaceID workspace.ID, proxyId string) ([]*Model, error)
	// PublishUpdated publishes a monitor-updated event for each monitor, so that the scheduler and
	// the probes load their config again
	PublishUpdated(ctx context.Context, monitors []*Model)
	// PublishActiveUpdated publishes a monitor-updated event for each active monitor of the
	// workspace, so that the scheduler and the probes pick up monitors that started to run without
	// being changed: those of a workspace whose suspension was lifted (PP-155).
	PublishActiveUpdated(ctx context.Context, workspaceID workspace.ID) error
	FindByProxyId(ctx context.Context, workspaceID workspace.ID, proxyId string) ([]*Model, error)

	GetStatPoints(ctx context.Context, workspaceID workspace.ID, id, probeID string, since, until time.Time, granularity string) (*StatPointsSummaryDto, error)
	GetUptimeStats(ctx context.Context, workspaceID workspace.ID, id, probeID string) (*CustomUptimeStatsDto, error)
	// GetUptime24hAnyWorkspace returns the monitor's uptime over the last 24 hours as a percentage,
	// from the checks one probe ran (all of them when probeID is empty), with one stats read. It
	// is nil when the period has no Up or Down heartbeat, which is not the same as 0%. It is for
	// public status pages and badges.
	GetUptime24hAnyWorkspace(ctx context.Context, id, probeID string) (*float64, error)

	// FindOneByPushTokenAnyWorkspace finds the monitor a push token belongs to: the token alone
	// names the monitor, and so its workspace
	FindOneByPushTokenAnyWorkspace(ctx context.Context, pushToken string) (*Model, error)
	ResetMonitorData(ctx context.Context, workspaceID workspace.ID, id string) error
	// RepairStoredStatusesAnyWorkspace is the job at startup that repairs the monitors of every
	// workspace
	RepairStoredStatusesAnyWorkspace(ctx context.Context) (int, error)
	// AssignProbeToAllAnyWorkspace adds the probe to every monitor of the install that isn't a
	// push or manual monitor, paused ones included, of one of the types (every type when there are none)
	// and doesn't run on it yet, and returns how many it added. A probe belongs to the install, so
	// it is assigned the monitors of every workspace. The monitors keep their other probes and
	// their location rule. A monitor that runs on as many probes as its workspace's limit allows
	// (PP-160) is skipped, which is logged. claim, when it isn't nil, runs first in the same transaction, and
	// nothing is assigned when it says false: a caller that must assign once passes the step that
	// clears its flag, so that the flag is cleared only if the assignment is stored. It returns
	// the error of an unknown probe, and of a claim or write that fails, with nothing assigned.
	AssignProbeToAllAnyWorkspace(ctx context.Context, probeID string, supportedTypes []string, claim func(ctx context.Context) (bool, error)) (int, error)
}

// StatusRepairPageSize is how many monitors RepairStoredStatuses reads at a time.
const StatusRepairPageSize = 100

type StatPoint struct {
	Up          int     `json:"up"`
	Down        int     `json:"down"`
	Maintenance int     `json:"maintenance"`
	Ping        float64 `json:"ping"`
	PingMin     float64 `json:"ping_min"`
	PingMax     float64 `json:"ping_max"`
	Timestamp   int64   `json:"timestamp"`
}

type MonitorServiceImpl struct {
	monitorRepository          MonitorRepository
	transactor                 dbtx.Transactor
	heartbeatService           heartbeat.Service
	eventBus                   events.EventBus
	monitorNotificationService monitor_notification.Service
	monitorTagService          monitor_tag.Service
	executorRegistry           *executor.ExecutorRegistry
	statPointsService          stats.Service
	probes                     ProbeLookup
	logger                     *zap.SugaredLogger
	// disabledTypes are the monitor types the install turns off (DISABLED_MONITOR_TYPES, PP-157)
	disabledTypes []string
	// minCheckInterval is MIN_CHECK_INTERVAL in seconds (PP-159): the smallest interval and retry
	// interval a write may set, and what the checks use for a monitor stored with less. 0 is no
	// minimum beyond the DTOs'.
	minCheckInterval int
	// limits are the workspaces' limits (PP-160). Without them no workspace has any.
	limits limits.Source
}

// ServiceOption changes how the monitor service behaves, for an install that has a reason to
type ServiceOption func(*MonitorServiceImpl)

// WithServiceLimits tells the service each workspace's limits, which it enforces: how many active
// monitors the workspace may have, the shortest check interval it may set beside MIN_CHECK_INTERVAL,
// and how many probes one of its monitors may run on. Without it no workspace has limits.
func WithServiceLimits(source limits.Source) ServiceOption {
	return func(s *MonitorServiceImpl) { s.limits = source }
}

// WithServiceDisabledTypes tells the service which monitor types the install turns off, so that it
// refuses to create a monitor of one or to change a monitor's type to one. Without it no type is
// disabled.
func WithServiceDisabledTypes(types []string) ServiceOption {
	return func(s *MonitorServiceImpl) { s.disabledTypes = types }
}

// WithServiceMinCheckInterval sets the smallest check interval and retry interval, in seconds, that
// a create or an update may set. The reads that serve the checks (the AnyWorkspace ones, which the
// scheduler, the watchdog and the probe protocol use) give a monitor stored with less as the
// minimum; the workspace's own reads give what is stored. Without it there is no minimum beyond the
// DTOs' (20), which the controllers enforce: package monitor's dig passes it only when the install
// raises MIN_CHECK_INTERVAL above 20.
func WithServiceMinCheckInterval(seconds int) ServiceOption {
	return func(s *MonitorServiceImpl) { s.minCheckInterval = seconds }
}

func NewMonitorService(
	monitorRepository MonitorRepository,
	transactor dbtx.Transactor,
	heartbeatService heartbeat.Service,
	eventBus events.EventBus,
	monitorNotificationService monitor_notification.Service,
	monitorTagService monitor_tag.Service,
	executorRegistry *executor.ExecutorRegistry,
	statPointsService stats.Service,
	probes ProbeLookup,
	logger *zap.SugaredLogger,
	opts ...ServiceOption,
) Service {
	s := &MonitorServiceImpl{
		monitorRepository:          monitorRepository,
		transactor:                 transactor,
		heartbeatService:           heartbeatService,
		eventBus:                   eventBus,
		monitorNotificationService: monitorNotificationService,
		monitorTagService:          monitorTagService,
		executorRegistry:           executorRegistry,
		statPointsService:          statPointsService,
		probes:                     probes,
		logger:                     logger.Named("[monitor-service]"),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// requireTypeEnabled refuses a monitor type that the install turns off
func (mr *MonitorServiceImpl) requireTypeEnabled(monitorType string) error {
	if slices.Contains(mr.disabledTypes, monitorType) {
		return monitorTypeDisabledError(monitorType)
	}
	return nil
}

// limitsOf are the workspace's limits (PP-160), none without a source
func (mr *MonitorServiceImpl) limitsOf(ctx context.Context, workspaceID workspace.ID) (limits.Limits, error) {
	if mr.limits == nil {
		return limits.Limits{}, nil
	}
	l, _, err := mr.limits.For(ctx, workspaceID)
	if err != nil {
		return limits.Limits{}, fmt.Errorf("read the workspace's limits: %w", err)
	}
	return l, nil
}

// snapshot is every workspace's limits, for a read that covers many: an empty one without a source
func (mr *MonitorServiceImpl) snapshot(ctx context.Context) (limits.Snapshot, error) {
	if mr.limits == nil {
		return limits.Snapshot{}, nil
	}
	snapshot, err := mr.limits.Snapshot(ctx)
	if err != nil {
		return limits.Snapshot{}, fmt.Errorf("read the workspaces' limits: %w", err)
	}
	return snapshot, nil
}

// minimumFor is the smallest check interval and retry interval a monitor of a workspace with the
// limits may have: the stricter of the install's MIN_CHECK_INTERVAL and the workspace's limit
func (mr *MonitorServiceImpl) minimumFor(l limits.Limits) int {
	if l.MinCheckInterval == nil {
		return mr.minCheckInterval
	}
	return max(mr.minCheckInterval, *l.MinCheckInterval)
}

// requireIntervals refuses an interval or retry interval below the minimum. A zero value counts: the
// DTOs refuse it too, and 0 is no way around the minimum.
func requireIntervals(minimum int, interval, retryInterval *int) error {
	if interval != nil && *interval < minimum {
		return intervalTooShortError("interval", *interval, minimum)
	}
	if retryInterval != nil && *retryInterval < minimum {
		return intervalTooShortError("retry_interval", *retryInterval, minimum)
	}
	return nil
}

// requireRoomForActive refuses a write that adds an active monitor to a workspace that has as many
// as its limit, or more. It holds the workspace first, in the caller's transaction, so that two
// such writes at once count one after the other (limits.LockWorkspace). An update holds it already,
// from before it read the monitor (holdForLimits), and holding it again changes nothing.
func (mr *MonitorServiceImpl) requireRoomForActive(ctx context.Context, workspaceID workspace.ID, l limits.Limits) error {
	if l.Monitors == nil {
		return nil
	}
	if err := mr.monitorRepository.LockWorkspace(ctx, workspaceID); err != nil {
		return fmt.Errorf("lock the workspace: %w", err)
	}
	active, err := mr.monitorRepository.CountActive(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("count the active monitors: %w", err)
	}
	if active >= *l.Monitors {
		return limits.Reached(limits.Monitors, *l.Monitors)
	}
	return nil
}

// holdForLimits holds the workspace, in the caller's transaction, before an update that can go over
// one of its limits reads the monitor: one that makes the monitor active, or sets its probes. Read
// before, the monitor can change between the read and the write: a pause, and another monitor's
// resume, would let an edit that keeps it active pass the limit. Held, what the update is checked
// against is what it writes over, and no other write that counts against the limit lands between.
func (mr *MonitorServiceImpl) holdForLimits(ctx context.Context, workspaceID workspace.ID, l limits.Limits, activates, setsProbes bool) error {
	if !(activates && l.Monitors != nil) && !(setsProbes && l.ProbesPerMonitor != nil) {
		return nil
	}
	if err := mr.monitorRepository.LockWorkspace(ctx, workspaceID); err != nil {
		return fmt.Errorf("lock the workspace: %w", err)
	}
	return nil
}

// requireProbesWithin refuses more probes than a monitor of the workspace may run on
func requireProbesWithin(l limits.Limits, probeIDs []string) error {
	if l.ProbesPerMonitor != nil && len(probeIDs) > *l.ProbesPerMonitor {
		return limits.Reached(limits.Probes, *l.ProbesPerMonitor)
	}
	return nil
}

// MinCheckInterval is the smallest interval and retry interval a write to the workspace may set:
// what the service enforces (the stricter of MIN_CHECK_INTERVAL and the workspace's own limit,
// minimumFor), and never below the DTOs' 20, which the service leaves to them
func (mr *MonitorServiceImpl) MinCheckInterval(ctx context.Context, workspaceID workspace.ID) (int, error) {
	l, err := mr.limitsOf(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	return max(mr.minimumFor(l), config.AbsoluteMinCheckInterval), nil
}

// atMinimum gives a monitor stored with a check interval or retry interval below the minimum of its
// workspace the minimum, for the checks to run on. The model is the caller's own copy, fresh from
// the repository.
func (mr *MonitorServiceImpl) atMinimum(m *Model, snapshot limits.Snapshot) *Model {
	if m == nil {
		return m
	}
	l, _ := snapshot.For(m.WorkspaceID)
	minimum := mr.minimumFor(l)
	if minimum <= 0 {
		return m
	}
	m.Interval = max(m.Interval, minimum)
	m.RetryInterval = max(m.RetryInterval, minimum)
	return m
}

// atMinimumOne is atMinimum for a monitor just read, with the limits looked up once
func (mr *MonitorServiceImpl) atMinimumOne(ctx context.Context, m *Model, err error) (*Model, error) {
	if err != nil || m == nil {
		return m, err
	}
	snapshot, err := mr.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return mr.atMinimum(m, snapshot), nil
}

// atMinimumAll is atMinimum for a list, with the limits looked up once for the lot
func (mr *MonitorServiceImpl) atMinimumAll(ctx context.Context, monitors []*Model, err error) ([]*Model, error) {
	if err != nil {
		return nil, err
	}
	snapshot, err := mr.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range monitors {
		mr.atMinimum(m, snapshot)
	}
	return monitors, nil
}

// pushTokenFromConfig extracts the push token from a push monitor's JSON
// config. It is used as a fallback when the top-level push_token field is
// empty, so that FindOneByPushToken can locate the monitor. See issue 234.
func pushTokenFromConfig(config string) string {
	if config == "" {
		return ""
	}
	var cfg struct {
		PushToken string `json:"pushToken"`
	}
	if err := json.Unmarshal([]byte(config), &cfg); err != nil {
		return ""
	}
	return cfg.PushToken
}

func (mr *MonitorServiceImpl) Create(ctx context.Context, workspaceID workspace.ID, monitorCreateDto *CreateUpdateDto) (*Model, error) {
	createdModel, err := mr.CreateWithoutEvent(ctx, workspaceID, monitorCreateDto)
	if err != nil {
		return nil, err
	}

	// Emit monitor created event
	mr.publishMonitor(ctx, events.MonitorCreated, createdModel)

	return createdModel, nil
}

// CreateWithoutEvent is Create without the monitor-created event: the caller publishes it with
// PublishCreated once its own transaction has committed
func (mr *MonitorServiceImpl) CreateWithoutEvent(ctx context.Context, workspaceID workspace.ID, monitorCreateDto *CreateUpdateDto) (*Model, error) {
	if err := mr.requireTypeEnabled(monitorCreateDto.Type); err != nil {
		return nil, err
	}
	workspaceLimits, err := mr.limitsOf(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if err := requireIntervals(mr.minimumFor(workspaceLimits), &monitorCreateDto.Interval, &monitorCreateDto.RetryInterval); err != nil {
		return nil, err
	}
	lowerLinkIDs(monitorCreateDto)
	slowCfg, err := resolveCreateSlowResponse(monitorCreateDto)
	if err != nil {
		return nil, err
	}
	createModel := newCreateModel(workspaceID, monitorCreateDto, slowCfg)
	if createModel.Type == "push" && createModel.PushToken == "" {
		createModel.PushToken = pushTokenFromConfig(createModel.Config)
	}
	if err := mr.chooseCreateProbes(ctx, monitorCreateDto, createModel, workspaceLimits); err != nil {
		return nil, err
	}

	// The monitor and its links are stored together or not at all, and the event comes after
	// they are committed, so a listener that reads the monitor's links finds them.
	var createdModel *Model
	err = mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		createdModel, err = mr.storeCreated(ctx, workspaceID, workspaceLimits, createModel, monitorCreateDto)
		return err
	})
	if err != nil {
		return nil, err
	}

	return createdModel, nil
}

// newCreateModel is the monitor a create request asks for, before its probes are chosen
func newCreateModel(workspaceID workspace.ID, monitorCreateDto *CreateUpdateDto, slowCfg slowResponseConfig) *Model {
	return &Model{
		WorkspaceID:    workspaceID,
		Type:           monitorCreateDto.Type,
		Name:           monitorCreateDto.Name,
		Icon:           iconOr(monitorCreateDto.Icon, ""),
		Interval:       monitorCreateDto.Interval,
		Timeout:        monitorCreateDto.Timeout,
		MaxRetries:     monitorCreateDto.MaxRetries,
		RetryInterval:  monitorCreateDto.RetryInterval,
		ResendInterval: monitorCreateDto.ResendInterval,
		Active:         monitorCreateDto.Active,
		Status:         shared.MonitorStatusPending,
		CreatedAt:      time.Now().UTC(),
		Config:         monitorCreateDto.Config,
		ProxyId:        monitorCreateDto.ProxyId,
		PushToken:      monitorCreateDto.PushToken,
		GroupID:        groupNamed(monitorCreateDto.GroupID),
		ProbeIDs:       monitorCreateDto.ProbeIDs,

		UpsideDown:               isTrue(monitorCreateDto.UpsideDown),
		LocationRule:             locationRuleOrAny(monitorCreateDto.LocationRule),
		LocationThreshold:        monitorCreateDto.LocationThreshold,
		DomainExpiryNotification: monitorCreateDto.DomainExpiryNotification != nil && *monitorCreateDto.DomainExpiryNotification,
		SlowResponseMode:         slowCfg.mode,
		SlowResponseThresholdMs:  slowCfg.thresholdMs,
		SlowResponseMultiplier:   slowCfg.multiplier,
		SlowResponseMinMs:        slowCfg.minMs,
		SlowResponseConsecutive:  slowCfg.consecutive,
	}
}

// chooseCreateProbes checks the probes a create asks for, or gives the monitor the default ones, and
// checks its location rule against the number of probes it runs on.
func (mr *MonitorServiceImpl) chooseCreateProbes(ctx context.Context, monitorCreateDto *CreateUpdateDto, createModel *Model, workspaceLimits limits.Limits) error {
	// A monitor created without probes (none, which is not an empty list) runs on the default
	// probes that run its type, and on the local one when there are none. The workspace's limit cuts
	// the defaults to the first ones, in their order, and refuses more probes chosen.
	var probes int
	var err error
	if monitorCreateDto.ProbeIDs != nil {
		probes, err = mr.checkChosenProbes(ctx, monitorCreateDto, workspaceLimits)
	} else {
		probes, err = mr.giveDefaultProbes(ctx, monitorCreateDto, createModel, workspaceLimits)
	}
	if err != nil {
		return err
	}
	return validateLocationRule(createModel.LocationRule, createModel.LocationThreshold, probes)
}

// checkChosenProbes refuses more probes than the workspace allows and probes that don't fit the
// type, and returns how many the monitor runs on
func (mr *MonitorServiceImpl) checkChosenProbes(ctx context.Context, monitorCreateDto *CreateUpdateDto, workspaceLimits limits.Limits) (int, error) {
	if err := requireProbesWithin(workspaceLimits, monitorCreateDto.ProbeIDs); err != nil {
		return 0, err
	}
	if err := mr.validateProbes(ctx, monitorCreateDto.Type, monitorCreateDto.ProbeIDs); err != nil {
		return 0, err
	}
	return len(monitorCreateDto.ProbeIDs), nil
}

// giveDefaultProbes gives the monitor the default probes that run its type, the first ones the
// workspace's limit allows, and returns how many it runs on: the local probe alone when there are none
func (mr *MonitorServiceImpl) giveDefaultProbes(ctx context.Context, monitorCreateDto *CreateUpdateDto, createModel *Model, workspaceLimits limits.Limits) (int, error) {
	defaults, err := mr.defaultProbeIDs(ctx, monitorCreateDto.Type)
	if err != nil {
		return 0, err
	}
	if most := workspaceLimits.ProbesPerMonitor; most != nil && len(defaults) > *most {
		defaults = defaults[:*most]
	}
	if len(defaults) == 0 {
		return 1, nil
	}
	createModel.ProbeIDs = defaults
	return len(defaults), nil
}

// storeCreated writes the monitor and its links in the caller's transaction
func (mr *MonitorServiceImpl) storeCreated(ctx context.Context, workspaceID workspace.ID, workspaceLimits limits.Limits, createModel *Model, monitorCreateDto *CreateUpdateDto) (*Model, error) {
	// A paused monitor doesn't count against the limit of active monitors, so only an active
	// one needs room
	if createModel.Active {
		if err := mr.requireRoomForActive(ctx, workspaceID, workspaceLimits); err != nil {
			return nil, err
		}
	}
	// The channels, tags and proxy the monitor names must be its workspace's, and all of them
	// are checked before the monitor or a link is written
	if err := mr.requireLinks(ctx, workspaceID, monitorCreateDto.NotificationIds, monitorCreateDto.TagIds, monitorCreateDto.ProxyId); err != nil {
		return nil, err
	}
	if err := mr.holdForGroup(ctx, workspaceID, monitorCreateDto.GroupID); err != nil {
		return nil, err
	}
	if err := mr.requireGroup(ctx, workspaceID, monitorCreateDto.GroupID); err != nil {
		return nil, err
	}
	createdModel, err := mr.monitorRepository.Create(ctx, workspaceID, createModel)
	if err != nil {
		return nil, err
	}
	return createdModel, mr.createLinks(ctx, createdModel.ID, monitorCreateDto.NotificationIds, monitorCreateDto.TagIds)
}

func (mr *MonitorServiceImpl) PublishCreated(ctx context.Context, monitors []*Model) {
	for _, m := range monitors {
		mr.publishMonitor(ctx, events.MonitorCreated, m)
	}
}

func (mr *MonitorServiceImpl) TypeDisabled(monitorType string) bool {
	return mr.requireTypeEnabled(monitorType) != nil
}

func (mr *MonitorServiceImpl) PushTokenTaken(ctx context.Context, pushToken string) (bool, error) {
	found, err := mr.monitorRepository.FindOneByPushTokenAnyWorkspace(ctx, pushToken)
	if err != nil {
		return false, err
	}
	return found != nil, nil
}

func (mr *MonitorServiceImpl) FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error) {
	return mr.monitorRepository.FindByID(ctx, workspaceID, id)
}

func (mr *MonitorServiceImpl) FindByIDAnyWorkspace(ctx context.Context, id string) (*Model, error) {
	found, err := mr.monitorRepository.FindByIDAnyWorkspace(ctx, id)
	return mr.atMinimumOne(ctx, found, err)
}

func (mr *MonitorServiceImpl) FindByIDs(ctx context.Context, workspaceID workspace.ID, ids []string) ([]*Model, error) {
	return mr.monitorRepository.FindByIDs(ctx, workspaceID, ids)
}

func (mr *MonitorServiceImpl) FindByIDsAnyWorkspace(ctx context.Context, ids []string) ([]*Model, error) {
	found, err := mr.monitorRepository.FindByIDsAnyWorkspace(ctx, ids)
	return mr.atMinimumAll(ctx, found, err)
}

func (mr *MonitorServiceImpl) FindAll(ctx context.Context, workspaceID workspace.ID, page int, limit int, q string, active *bool, status *int, tagIds []string, monitorType string) ([]*Model, error) {
	monitors, err := mr.monitorRepository.FindAll(ctx, workspaceID, page, limit, q, active, status, tagIds, monitorType)
	if err != nil {
		return nil, err
	}

	return monitors, nil
}

func (mr *MonitorServiceImpl) FindAllInGroup(ctx context.Context, workspaceID workspace.ID, groupID string, page int, limit int, q string, active *bool, status *int, tagIds []string, monitorType string) ([]*Model, error) {
	return mr.monitorRepository.FindAllInGroup(ctx, workspaceID, groupID, page, limit, q, active, status, tagIds, monitorType)
}

func (mr *MonitorServiceImpl) FindAllAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error) {
	return mr.monitorRepository.FindAllAnyWorkspace(ctx, page, limit)
}

func (mr *MonitorServiceImpl) FindActiveAnyWorkspace(ctx context.Context) ([]*Model, error) {
	found, err := mr.monitorRepository.FindActiveAnyWorkspace(ctx)
	return mr.atMinimumAll(ctx, found, err)
}

func (mr *MonitorServiceImpl) FindActivePaginatedAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error) {
	found, err := mr.monitorRepository.FindActivePaginatedAnyWorkspace(ctx, page, limit)
	return mr.atMinimumAll(ctx, found, err)
}

func (mr *MonitorServiceImpl) FindActiveByProbeAnyWorkspace(ctx context.Context, probeID string, page int, limit int) ([]*Model, error) {
	found, err := mr.monitorRepository.FindActiveByProbeAnyWorkspace(ctx, probeID, page, limit)
	return mr.atMinimumAll(ctx, found, err)
}

func (mr *MonitorServiceImpl) UpdateFull(ctx context.Context, workspaceID workspace.ID, id string, monitor *CreateUpdateDto) (*Model, error) {
	workspaceLimits, err := mr.limitsOf(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if err := requireIntervals(mr.minimumFor(workspaceLimits), &monitor.Interval, &monitor.RetryInterval); err != nil {
		return nil, err
	}
	lowerLinkIDs(monitor)
	model := newFullUpdateModel(id, monitor)
	if model.Type == "push" && model.PushToken == "" {
		model.PushToken = pushTokenFromConfig(model.Config)
	}

	// The monitor and its links change together or not at all. The monitor is read before the
	// update, to check its probes against the type it will have, and back after it: the response
	// and the event carry what is stored, including its status and created_at.
	var updatedMonitor *Model
	err = mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		updatedMonitor, err = mr.storeFullUpdate(ctx, workspaceID, id, workspaceLimits, monitor, model)
		return err
	})
	if err != nil {
		return nil, err
	}

	// Emit monitor updated event, once the update is committed
	mr.publishMonitor(ctx, events.MonitorUpdated, updatedMonitor)

	return updatedMonitor, nil
}

// newFullUpdateModel is the monitor a full update asks for, before its location rule is checked
func newFullUpdateModel(id string, monitor *CreateUpdateDto) *Model {
	return &Model{
		ID:             id,
		Name:           monitor.Name,
		Type:           monitor.Type,
		Interval:       monitor.Interval,
		Timeout:        monitor.Timeout,
		MaxRetries:     monitor.MaxRetries,
		RetryInterval:  monitor.RetryInterval,
		ResendInterval: monitor.ResendInterval,
		Active:         monitor.Active,
		UpdatedAt:      time.Now().UTC(),
		Config:         monitor.Config,
		ProxyId:        monitor.ProxyId,
		PushToken:      monitor.PushToken,
		ProbeIDs:       monitor.ProbeIDs,
	}
}

// storeFullUpdate checks the update against the monitor as it is stored, then writes it and its
// links and reads the monitor back, in the caller's transaction
func (mr *MonitorServiceImpl) storeFullUpdate(ctx context.Context, workspaceID workspace.ID, id string, workspaceLimits limits.Limits, monitor *CreateUpdateDto, model *Model) (*Model, error) {
	if err := mr.holdForFullUpdate(ctx, workspaceID, workspaceLimits, monitor); err != nil {
		return nil, err
	}
	current, err := mr.findInWorkspace(ctx, workspaceID, id)
	if err != nil {
		return nil, err
	}
	if err := mr.requireFullUpdateAllowed(ctx, workspaceID, workspaceLimits, current, monitor); err != nil {
		return nil, err
	}
	if err := mr.validateFullShape(ctx, current, monitor, model); err != nil {
		return nil, err
	}
	if err := mr.requireLinks(ctx, workspaceID, monitor.NotificationIds, monitor.TagIds, monitor.ProxyId); err != nil {
		return nil, err
	}
	if err := mr.requireGroup(ctx, workspaceID, monitor.GroupID); err != nil {
		return nil, err
	}
	if err := mr.monitorRepository.UpdateFull(ctx, workspaceID, id, model); err != nil {
		return nil, err
	}
	if err := mr.replaceLinks(ctx, id, monitor.NotificationIds, monitor.TagIds); err != nil {
		return nil, err
	}
	if err := mr.changeGroup(ctx, workspaceID, current, monitor.GroupID); err != nil {
		return nil, err
	}
	return mr.findInWorkspace(ctx, workspaceID, id)
}

// holdForFullUpdate holds the workspace, before the monitor is read, for an update that can go over
// one of its limits (holdForLimits) or that names a group (holdForGroup)
func (mr *MonitorServiceImpl) holdForFullUpdate(ctx context.Context, workspaceID workspace.ID, workspaceLimits limits.Limits, monitor *CreateUpdateDto) error {
	if err := mr.holdForLimits(ctx, workspaceID, workspaceLimits, monitor.Active, monitor.ProbeIDs != nil); err != nil {
		return err
	}
	return mr.holdForGroup(ctx, workspaceID, monitor.GroupID)
}

// validateFullShape checks the probes, location rule and slow response config against the monitor
// as it will be, and sets the resolved values and the domain expiry setting the update writes: a
// request without one keeps the monitor's
func (mr *MonitorServiceImpl) validateFullShape(ctx context.Context, current *Model, monitor *CreateUpdateDto, model *Model) error {
	if err := mr.validateFullProbes(ctx, current, monitor); err != nil {
		return err
	}
	model.Icon = iconOr(monitor.Icon, current.Icon)
	model.DomainExpiryNotification = current.DomainExpiryNotification
	if monitor.DomainExpiryNotification != nil {
		model.DomainExpiryNotification = *monitor.DomainExpiryNotification
	}
	// The rule is checked against the probes the monitor will have
	var err error
	model.LocationRule, model.LocationThreshold, err = validateFullLocationRule(current, monitor)
	if err != nil {
		return err
	}
	slowCfg, err := resolveFullSlowResponse(current, monitor)
	if err != nil {
		return err
	}
	model.UpsideDown = upsideDownAfter(current, monitor.UpsideDown)
	if err := requireNoSlowResponseUpsideDown(model.UpsideDown, slowCfg.mode); err != nil {
		return err
	}
	model.SlowResponseMode = slowCfg.mode
	model.SlowResponseThresholdMs = slowCfg.thresholdMs
	model.SlowResponseMultiplier = slowCfg.multiplier
	model.SlowResponseMinMs = slowCfg.minMs
	model.SlowResponseConsecutive = slowCfg.consecutive
	return nil
}

// requireFullUpdateAllowed refuses a full update that gives the monitor a type the install turns
// off, resumes it in a workspace that has no room for another active monitor, or sets more probes
// than the workspace allows
func (mr *MonitorServiceImpl) requireFullUpdateAllowed(ctx context.Context, workspaceID workspace.ID, workspaceLimits limits.Limits, current *Model, monitor *CreateUpdateDto) error {
	// A monitor that already has a disabled type can still be edited, but not given one
	if monitor.Type != current.Type {
		if err := mr.requireTypeEnabled(monitor.Type); err != nil {
			return err
		}
	}
	// Resuming a paused monitor adds an active one
	if monitor.Active && !current.Active {
		if err := mr.requireRoomForActive(ctx, workspaceID, workspaceLimits); err != nil {
			return err
		}
	}
	if monitor.ProbeIDs != nil && !sameProbes(monitor.ProbeIDs, currentProbeIDs(current)) {
		return requireProbesWithin(workspaceLimits, monitor.ProbeIDs)
	}
	return nil
}

// findInWorkspace reads the monitor in the workspace, and it is ErrMonitorNotFound when it isn't there
func (mr *MonitorServiceImpl) findInWorkspace(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error) {
	found, err := mr.FindByID(ctx, workspaceID, id)
	return orNotFound(found, err, id)
}

// orNotFound is the result of a read of a monitor that has to be there: its error, or
// ErrMonitorNotFound when it found nothing
func orNotFound(found *Model, err error, id string) (*Model, error) {
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, fmt.Errorf("%w: monitor %s", ErrMonitorNotFound, id)
	}
	return found, nil
}

func (mr *MonitorServiceImpl) UpdatePartial(ctx context.Context, workspaceID workspace.ID, id string, monitor *PartialUpdateDto, noPublish bool) (*Model, error) {
	return mr.updatePartial(ctx, &workspaceID, id, monitor, noPublish)
}

func (mr *MonitorServiceImpl) UpdatePartialAnyWorkspace(ctx context.Context, id string, monitor *PartialUpdateDto, noPublish bool) (*Model, error) {
	return mr.updatePartial(ctx, nil, id, monitor, noPublish)
}

// find reads the monitor in the workspace, or across workspaces when there is none. A monitor of
// another workspace is not found.
func (mr *MonitorServiceImpl) find(ctx context.Context, workspaceID *workspace.ID, id string) (*Model, error) {
	if workspaceID == nil {
		return mr.monitorRepository.FindByIDAnyWorkspace(ctx, id)
	}
	return mr.monitorRepository.FindByID(ctx, *workspaceID, id)
}

// updatePartial is UpdatePartial in the workspace, or across workspaces when there is none
func (mr *MonitorServiceImpl) updatePartial(ctx context.Context, workspaceID *workspace.ID, id string, monitor *PartialUpdateDto, noPublish bool) (*Model, error) {
	monitor.NotificationIds = utils.LowerUUIDs(monitor.NotificationIds)
	monitor.TagIds = utils.LowerUUIDs(monitor.TagIds)
	if monitor.ProxyId != nil {
		lowered := utils.LowerUUID(*monitor.ProxyId)
		monitor.ProxyId = &lowered
	}
	if monitor.GroupID != nil {
		lowered := utils.LowerUUID(*monitor.GroupID)
		monitor.GroupID = &lowered
	}
	model := newPartialUpdateModel(id, monitor)
	// The two calls that go across workspaces when the update has none are made here, in the one
	// function the isolation test lists, and handed down
	repo := partialRepository{
		ownerOf: mr.monitorRepository.FindWorkspaceIDAnyWorkspace,
		lock: func(ctx context.Context, changesKey bool) error {
			if workspaceID == nil {
				return mr.monitorRepository.LockMonitorAnyWorkspace(ctx, id, changesKey)
			}
			return mr.monitorRepository.LockMonitor(ctx, *workspaceID, id, changesKey)
		},
		write: func(ctx context.Context, model *UpdateModel) error {
			if workspaceID == nil {
				return mr.monitorRepository.UpdatePartialAnyWorkspace(ctx, id, model)
			}
			return mr.monitorRepository.UpdatePartial(ctx, *workspaceID, id, model)
		},
	}

	// The monitor and its links change together or not at all. The monitor is read inside the
	// transaction, so that what the update is checked against is what it then changes. Links
	// change only when IDs are sent: a request without them leaves the links as they are.
	var updatedMonitor *Model
	err := mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		updatedMonitor, err = mr.storePartialUpdate(ctx, workspaceID, id, monitor, model, repo)
		return err
	})
	if err != nil {
		return nil, err
	}

	// Emit monitor updated event, once the update is committed
	if !noPublish {
		mr.publishMonitor(ctx, events.MonitorUpdated, updatedMonitor)
	}

	return updatedMonitor, nil
}

// partialRepository is what an update reaches the repository with: where the monitor's workspace
// is looked up, the hold of the monitor's row, and the write of the update, in the workspace or
// across workspaces
type partialRepository struct {
	ownerOf func(ctx context.Context, id string) (workspace.ID, bool, error)
	lock    func(ctx context.Context, changesKey bool) error
	write   func(ctx context.Context, model *UpdateModel) error
}

// newPartialUpdateModel is the update a partial update asks for, before its location rule is checked
func newPartialUpdateModel(id string, monitor *PartialUpdateDto) *UpdateModel {
	return &UpdateModel{
		ID:             &id,
		Type:           monitor.Type,
		Name:           monitor.Name,
		Interval:       monitor.Interval,
		Timeout:        monitor.Timeout,
		MaxRetries:     monitor.MaxRetries,
		RetryInterval:  monitor.RetryInterval,
		ResendInterval: monitor.ResendInterval,
		UpsideDown:     monitor.UpsideDown,
		Icon:           monitor.Icon,
		Active:         monitor.Active,
		Status:         monitor.Status,
		Config:         monitor.Config,
		ProxyId:        monitor.ProxyId,
		PushToken:      monitor.PushToken,
		ProbeIDs:       monitor.ProbeIDs,

		DomainExpiryNotification: monitor.DomainExpiryNotification,
	}
}

// storePartialUpdate checks the update against the monitor as it is stored, then writes it and its
// links and reads the monitor back, in the caller's transaction
func (mr *MonitorServiceImpl) storePartialUpdate(ctx context.Context, workspaceID *workspace.ID, id string, monitor *PartialUpdateDto, model *UpdateModel, repo partialRepository) (*Model, error) {
	scope, workspaceLimits, err := mr.holdForPartialUpdate(ctx, workspaceID, id, monitor, repo)
	if err != nil {
		return nil, err
	}
	// The monitor is held from here to the commit, after the workspace (the order create, full
	// update and probe assignment take them in), so that what the update is checked against is
	// what it writes over: two updates at once can't each pass against the same old values. What
	// waits for the hold: another update or delete of the monitor, and the recording of a probe's
	// result. Heartbeats and probe rows that refer to the monitor are written beside it, unless
	// the update sets the push token (see LockMonitor).
	if err := repo.lock(ctx, mayChangePushToken(monitor)); err != nil {
		return nil, fmt.Errorf("lock the monitor: %w", err)
	}
	current, err := mr.findExisting(ctx, workspaceID, id)
	if err != nil {
		return nil, err
	}
	if err := mr.requirePartialTypeAndConfig(current, monitor); err != nil {
		return nil, err
	}
	if scope == nil {
		if workspaceLimits, err = mr.limitsOf(ctx, current.WorkspaceID); err != nil {
			return nil, err
		}
	}
	if err := mr.requirePartialWithinLimits(ctx, current, monitor, workspaceLimits); err != nil {
		return nil, err
	}
	if err := mr.validatePartialShape(ctx, current, monitor, model); err != nil {
		return nil, err
	}
	applyPartialPushToken(current, monitor, model)
	return mr.writePartialUpdate(ctx, workspaceID, current, monitor, model, repo)
}

// mayChangePushToken is whether the update can set the push_token column, which has a unique index:
// it sends the token, or a config, which sets the token of a push monitor (applyPartialPushToken).
// The type the monitor will have isn't known before it is read, so any config counts.
func mayChangePushToken(monitor *PartialUpdateDto) bool {
	return monitor.PushToken != nil || monitor.Config != nil
}

// applyPartialPushToken makes the push_token column follow config.pushToken when a PATCH
// carries the config without sending push_token, as create and full update do. The type the
// monitor has after the update decides, which the request does not always carry.
func applyPartialPushToken(current *Model, monitor *PartialUpdateDto, model *UpdateModel) {
	if monitor.Config == nil || monitor.PushToken != nil {
		return
	}
	monitorType := current.Type
	if monitor.Type != nil {
		monitorType = *monitor.Type
	}
	if monitorType != "push" {
		return
	}
	token := pushTokenFromConfig(*monitor.Config)
	model.PushToken = &token
}

// holdForPartialUpdate holds the workspace of an update that can go over one of its limits
// (holdForLimits), or that names a group (holdForGroup), before the monitor is read, and returns
// the workspace it holds with its limits. A
// background update knows the monitor alone, so it looks the workspace up first, when it makes the
// monitor active or sets its probes: a monitor never moves. Without a workspace the limits are none.
func (mr *MonitorServiceImpl) holdForPartialUpdate(ctx context.Context, workspaceID *workspace.ID, id string, monitor *PartialUpdateDto, repo partialRepository) (*workspace.ID, limits.Limits, error) {
	activates := monitor.Active != nil && *monitor.Active
	setsProbes := monitor.ProbeIDs != nil
	scope, err := mr.partialScope(ctx, workspaceID, id, activates || setsProbes, repo)
	if err != nil || scope == nil {
		return scope, limits.Limits{}, err
	}
	workspaceLimits, err := mr.limitsOf(ctx, *scope)
	if err != nil {
		return scope, workspaceLimits, err
	}
	if err := mr.holdForLimits(ctx, *scope, workspaceLimits, activates, setsProbes); err != nil {
		return scope, workspaceLimits, err
	}
	return scope, workspaceLimits, mr.holdForGroup(ctx, *scope, monitor.GroupID)
}

// partialScope is the workspace of the update: the request's, or for a background update that needs
// it, the one the monitor is in
func (mr *MonitorServiceImpl) partialScope(ctx context.Context, workspaceID *workspace.ID, id string, needed bool, repo partialRepository) (*workspace.ID, error) {
	if workspaceID != nil || !needed {
		return workspaceID, nil
	}
	owner, found, err := repo.ownerOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: monitor %s", ErrMonitorNotFound, id)
	}
	return &owner, nil
}

// findExisting reads the monitor in the workspace, or across workspaces when there is none, and it
// is ErrMonitorNotFound when it isn't there
func (mr *MonitorServiceImpl) findExisting(ctx context.Context, workspaceID *workspace.ID, id string) (*Model, error) {
	found, err := mr.find(ctx, workspaceID, id)
	return orNotFound(found, err, id)
}

// requirePartialTypeAndConfig refuses a type the install turns off, unless the monitor has it
// already, and a type and config that don't fit together
func (mr *MonitorServiceImpl) requirePartialTypeAndConfig(current *Model, monitor *PartialUpdateDto) error {
	if monitor.Type != nil && *monitor.Type != current.Type {
		if err := mr.requireTypeEnabled(*monitor.Type); err != nil {
			return err
		}
	}
	return mr.validatePartialConfig(current, monitor)
}

// requirePartialWithinLimits refuses an interval below the minimum, a resume of a monitor in a
// workspace that has no room for another active one, and more probes than the workspace allows
func (mr *MonitorServiceImpl) requirePartialWithinLimits(ctx context.Context, current *Model, monitor *PartialUpdateDto, workspaceLimits limits.Limits) error {
	// Only the intervals the request sends are checked: a monitor stored below the minimum can
	// still be renamed or paused
	if err := requireIntervals(mr.minimumFor(workspaceLimits), monitor.Interval, monitor.RetryInterval); err != nil {
		return err
	}
	// Resuming a paused monitor adds an active one; pausing is always allowed
	if monitor.Active != nil && *monitor.Active && !current.Active {
		if err := mr.requireRoomForActive(ctx, current.WorkspaceID, workspaceLimits); err != nil {
			return err
		}
	}
	if monitor.ProbeIDs != nil && !sameProbes(monitor.ProbeIDs, currentProbeIDs(current)) {
		return requireProbesWithin(workspaceLimits, monitor.ProbeIDs)
	}
	return nil
}

// validatePartialShape checks the timeout, the probes and the location rule against the monitor as
// it will be, and sets the rule the update writes
func (mr *MonitorServiceImpl) validatePartialShape(ctx context.Context, current *Model, monitor *PartialUpdateDto, model *UpdateModel) error {
	if err := validatePartialTimeout(current, monitor); err != nil {
		return err
	}
	if err := mr.validatePartialProbes(ctx, current, monitor); err != nil {
		return err
	}
	// The rule is checked against the probes the monitor will have, so an update that only
	// removes probes is checked too
	if err := validatePartialLocationRule(current, monitor); err != nil {
		return err
	}
	if rule, threshold, set := partialLocationRule(current, monitor); set {
		model.LocationRule, model.LocationThreshold = &rule, threshold
	}
	slowCfg, slowSet, err := resolvePartialSlowResponse(current, monitor)
	if err != nil {
		return err
	}
	slowMode := current.SlowResponseMode
	if slowSet {
		slowMode = slowCfg.mode
	}
	if err := requireNoSlowResponseUpsideDown(upsideDownAfter(current, monitor.UpsideDown), slowMode); err != nil {
		return err
	}
	if slowSet {
		model.SlowResponseMode = &slowCfg.mode
		model.SlowResponseThresholdMs = slowCfg.thresholdMs
		model.SlowResponseMultiplier = slowCfg.multiplier
		model.SlowResponseMinMs = slowCfg.minMs
		model.SlowResponseConsecutive = &slowCfg.consecutive
	}
	return nil
}

// writePartialUpdate writes the update and its links, and reads the monitor back
func (mr *MonitorServiceImpl) writePartialUpdate(ctx context.Context, workspaceID *workspace.ID, current *Model, monitor *PartialUpdateDto, model *UpdateModel, repo partialRepository) (*Model, error) {
	id := current.ID
	if err := mr.requirePartialLinks(ctx, workspaceID, monitor); err != nil {
		return nil, err
	}
	if err := repo.write(ctx, model); err != nil {
		return nil, err
	}
	if err := mr.syncPartialLinks(ctx, id, monitor); err != nil {
		return nil, err
	}
	// Only a request's update names a group
	if workspaceID != nil {
		if err := mr.changeGroup(ctx, *workspaceID, current, monitor.GroupID); err != nil {
			return nil, err
		}
	}
	return mr.findExisting(ctx, workspaceID, id)
}

// requirePartialLinks refuses links to records of another workspace. A background update changes a
// status and never links, so only a request's can name them.
func (mr *MonitorServiceImpl) requirePartialLinks(ctx context.Context, workspaceID *workspace.ID, monitor *PartialUpdateDto) error {
	if workspaceID == nil {
		return nil
	}
	proxyID := ""
	if monitor.ProxyId != nil {
		proxyID = *monitor.ProxyId
	}
	if err := mr.requireLinks(ctx, *workspaceID, monitor.NotificationIds, monitor.TagIds, proxyID); err != nil {
		return err
	}
	return mr.requireGroup(ctx, *workspaceID, monitor.GroupID)
}

// syncPartialLinks makes the IDs the update sends the monitor's links, channels and then tags. An
// update without IDs leaves the links as they are.
func (mr *MonitorServiceImpl) syncPartialLinks(ctx context.Context, id string, monitor *PartialUpdateDto) error {
	if len(monitor.NotificationIds) > 0 {
		if err := mr.syncNotificationLinks(ctx, id, monitor.NotificationIds); err != nil {
			return err
		}
	}
	if len(monitor.TagIds) > 0 {
		return mr.syncTagLinks(ctx, id, monitor.TagIds)
	}
	return nil
}

// validatePartialConfig checks that the type and config the monitor has after the update fit
// together. An update that changes neither leaves them unchecked: a status change, or a rename,
// doesn't depend on them.
func (mr *MonitorServiceImpl) validatePartialConfig(current *Model, update *PartialUpdateDto) error {
	if update.Type == nil && update.Config == nil {
		return nil
	}
	monitorType, config := current.Type, current.Config
	if update.Type != nil {
		monitorType = *update.Type
	}
	if update.Config != nil {
		config = *update.Config
	}
	if err := mr.ValidateMonitorConfig(monitorType, config); err != nil {
		return &InvalidConfigError{Err: err}
	}
	return nil
}

// validatePartialTimeout checks that the timeout is at most 0.8 x the check interval the monitor
// has after the update. An update that sends neither leaves them unchecked, so a monitor stored
// with a longer timeout can still be paused or renamed.
func validatePartialTimeout(current *Model, update *PartialUpdateDto) error {
	if update.Interval == nil && update.Timeout == nil {
		return nil
	}
	interval, timeout := current.Interval, current.Timeout
	if update.Interval != nil {
		interval = *update.Interval
	}
	if update.Timeout != nil {
		timeout = *update.Timeout
	}
	if timeoutTooLong(timeout, interval) {
		return &InvalidTimeoutError{Timeout: timeout, Interval: interval}
	}
	return nil
}

func (mr *MonitorServiceImpl) Delete(ctx context.Context, workspaceID workspace.ID, id string) error {
	// The monitor goes with its links, heartbeats and stats, or stays with all of them
	err := mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		current, err := mr.FindByID(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		if current == nil {
			return fmt.Errorf("%w: monitor %s", ErrMonitorNotFound, id)
		}
		if err := mr.heartbeatService.DeleteByMonitorID(ctx, id); err != nil {
			return fmt.Errorf("delete heartbeats: %w", err)
		}
		if err := mr.statPointsService.DeleteByMonitorID(ctx, id); err != nil {
			return fmt.Errorf("delete stats: %w", err)
		}
		if err := mr.monitorRepository.Delete(ctx, workspaceID, id); err != nil {
			return err
		}
		if err := mr.monitorNotificationService.DeleteByMonitorID(ctx, id); err != nil {
			return fmt.Errorf("delete notification channel links: %w", err)
		}
		if err := mr.monitorTagService.DeleteByMonitorID(ctx, id); err != nil {
			return fmt.Errorf("delete tag links: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Emit monitor deleted event, once the delete is committed
	if err := events.Publish(ctx, mr.eventBus, events.MonitorDeleted, id); err != nil {
		mr.logger.Errorw("Failed to publish monitor deleted event", "monitor_id", id, "error", err)
	}

	return nil
}

// requireLinks checks that the notification channels, tags and proxy a request names are in the
// workspace, and fails on the first that isn't. A monitor links only to records of its own
// workspace (docs/adr/0005 section 2), and a record of another workspace is refused as one that
// doesn't exist (section 8): the request fails with a 400 that names the kind.
// Callers check before they write anything, so a refusal changes nothing. An empty proxy ID is no
// proxy.
func (mr *MonitorServiceImpl) requireLinks(ctx context.Context, workspaceID workspace.ID, notificationIDs, tagIDs []string, proxyID string) error {
	if err := mr.monitorNotificationService.RequireChannels(ctx, workspaceID, distinct(notificationIDs)); err != nil {
		return fmt.Errorf("link notification channel: %w", err)
	}
	if err := mr.monitorTagService.RequireTags(ctx, workspaceID, distinct(tagIDs)); err != nil {
		return fmt.Errorf("link tag: %w", err)
	}
	if proxyID == "" {
		return nil
	}
	// An ID that isn't a UUID is no proxy, and PostgreSQL fails the query on it instead of finding
	// nothing. The query takes the lower case form, as the channels' and tags' do.
	parsed, err := uuid.Parse(proxyID)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrProxyNotFound, proxyID)
	}
	found, err := mr.monitorRepository.ProxyInWorkspace(ctx, workspaceID, parsed.String())
	if err != nil {
		return fmt.Errorf("find proxy: %w", err)
	}
	if !found {
		return fmt.Errorf("%w: %s", ErrProxyNotFound, proxyID)
	}
	return nil
}

func iconOr(icon *string, fallback string) string {
	if icon == nil {
		return fallback
	}
	return *icon
}

// groupNamed is the group a create names, "" for none
func groupNamed(groupID *string) string {
	if groupID == nil {
		return ""
	}
	return *groupID
}

// holdForGroup holds the workspace, in the caller's transaction, for a write that names a group, or
// none: the group can't be deleted, and the monitor can't be moved, until the write is committed
func (mr *MonitorServiceImpl) holdForGroup(ctx context.Context, workspaceID workspace.ID, groupID *string) error {
	if groupID == nil {
		return nil
	}
	if err := mr.monitorRepository.LockWorkspace(ctx, workspaceID); err != nil {
		return fmt.Errorf("lock the workspace: %w", err)
	}
	return nil
}

// requireGroup checks that the group a request names is in the workspace
func (mr *MonitorServiceImpl) requireGroup(ctx context.Context, workspaceID workspace.ID, groupID *string) error {
	if groupNamed(groupID) == "" {
		return nil
	}
	found, err := mr.monitorRepository.GroupInWorkspace(ctx, workspaceID, *groupID)
	if err != nil {
		return fmt.Errorf("find monitor group: %w", err)
	}
	if !found {
		return fmt.Errorf("%w: %s", ErrGroupNotFound, *groupID)
	}
	return nil
}

// changeGroup puts the monitor in the group an update names, when it is another one than the
// monitor's. There nobody has placed it yet. An update that names no group changes nothing.
func (mr *MonitorServiceImpl) changeGroup(ctx context.Context, workspaceID workspace.ID, current *Model, groupID *string) error {
	if groupID == nil || *groupID == current.GroupID {
		return nil
	}
	return mr.monitorRepository.Place(ctx, workspaceID, shared.Placed{ID: current.ID, Container: *groupID})
}

// createLinks links the monitor to each notification channel and tag, once for each ID however
// often the request repeats it. The first link that can't be saved fails the call; the caller's
// transaction decides what that undoes.
func (mr *MonitorServiceImpl) createLinks(ctx context.Context, monitorID string, notificationIDs, tagIDs []string) error {
	for _, notificationID := range distinct(notificationIDs) {
		if _, err := mr.monitorNotificationService.Create(ctx, monitorID, notificationID); err != nil {
			return fmt.Errorf("link notification channel %s: %w", notificationID, err)
		}
	}
	for _, tagID := range distinct(tagIDs) {
		if _, err := mr.monitorTagService.Create(ctx, monitorID, tagID); err != nil {
			return fmt.Errorf("link tag %s: %w", tagID, err)
		}
	}
	return nil
}

// lowerLinkIDs writes the IDs of the channels, tags and proxy a request names in lower case, which
// is how they are stored whatever case the request used.
func lowerLinkIDs(dto *CreateUpdateDto) {
	dto.NotificationIds = utils.LowerUUIDs(dto.NotificationIds)
	dto.TagIds = utils.LowerUUIDs(dto.TagIds)
	dto.ProxyId = utils.LowerUUID(dto.ProxyId)
	if dto.GroupID != nil {
		lowered := utils.LowerUUID(*dto.GroupID)
		dto.GroupID = &lowered
	}
}

// distinct returns the IDs without repeats, in the order they first appear.
func distinct(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

// replaceLinks unlinks the monitor from all its notification channels and tags and links it
// to the given ones.
func (mr *MonitorServiceImpl) replaceLinks(ctx context.Context, monitorID string, notificationIDs, tagIDs []string) error {
	if err := mr.monitorNotificationService.DeleteByMonitorID(ctx, monitorID); err != nil {
		return fmt.Errorf("unlink notification channels: %w", err)
	}
	if err := mr.monitorTagService.DeleteByMonitorID(ctx, monitorID); err != nil {
		return fmt.Errorf("unlink tags: %w", err)
	}
	return mr.createLinks(ctx, monitorID, notificationIDs, tagIDs)
}

// syncNotificationLinks makes the given notification channels the monitor's only ones: it
// unlinks the others and links the new ones, and leaves the links that stay as they are.
func (mr *MonitorServiceImpl) syncNotificationLinks(ctx context.Context, monitorID string, notificationIDs []string) error {
	existing, err := mr.monitorNotificationService.FindByMonitorID(ctx, monitorID)
	if err != nil {
		return fmt.Errorf("find notification channel links: %w", err)
	}
	wanted := make(map[string]bool, len(notificationIDs))
	for _, notificationID := range notificationIDs {
		wanted[notificationID] = true
	}

	linked := make(map[string]bool, len(notificationIDs))
	for _, link := range existing {
		if wanted[link.NotificationID] {
			linked[link.NotificationID] = true
			continue
		}
		if err := mr.monitorNotificationService.Delete(ctx, link.ID); err != nil {
			return fmt.Errorf("unlink notification channel %s: %w", link.NotificationID, err)
		}
	}
	for _, notificationID := range notificationIDs {
		if linked[notificationID] {
			continue
		}
		if _, err := mr.monitorNotificationService.Create(ctx, monitorID, notificationID); err != nil {
			return fmt.Errorf("link notification channel %s: %w", notificationID, err)
		}
		linked[notificationID] = true
	}
	return nil
}

// syncTagLinks is syncNotificationLinks for tags.
func (mr *MonitorServiceImpl) syncTagLinks(ctx context.Context, monitorID string, tagIDs []string) error {
	existing, err := mr.monitorTagService.FindByMonitorID(ctx, monitorID)
	if err != nil {
		return fmt.Errorf("find tag links: %w", err)
	}
	wanted := make(map[string]bool, len(tagIDs))
	for _, tagID := range tagIDs {
		wanted[tagID] = true
	}

	linked := make(map[string]bool, len(tagIDs))
	for _, link := range existing {
		if wanted[link.TagID] {
			linked[link.TagID] = true
			continue
		}
		if err := mr.monitorTagService.Delete(ctx, link.ID); err != nil {
			return fmt.Errorf("unlink tag %s: %w", link.TagID, err)
		}
	}
	for _, tagID := range tagIDs {
		if linked[tagID] {
			continue
		}
		if _, err := mr.monitorTagService.Create(ctx, monitorID, tagID); err != nil {
			return fmt.Errorf("link tag %s: %w", tagID, err)
		}
		linked[tagID] = true
	}
	return nil
}

// publishMonitor tells the other parts of the program, in this process and the others,
// that a monitor was created or changed. A failure is logged: the change is already stored.
func (mr *MonitorServiceImpl) publishMonitor(ctx context.Context, topic events.Topic[shared.Monitor], mon *Model) {
	if mon == nil {
		return
	}
	if err := events.Publish(ctx, mr.eventBus, topic, *mon); err != nil {
		mr.logger.Errorw("Failed to publish monitor event", "topic", topic.Name(), "monitor_id", mon.ID, "error", err)
	}
}

func (mr *MonitorServiceImpl) ValidateMonitorConfig(
	monitorType string,
	configJSON string,
) error {
	if mr.executorRegistry == nil {
		return fmt.Errorf("executor registry not available")
	}
	return mr.executorRegistry.ValidateConfig(monitorType, configJSON)
}

// requireMonitor loads the monitor in the workspace, and is ErrMonitorNotFound when it isn't
// there. Every read of a monitor's heartbeats or stats goes through it first.
func (mr *MonitorServiceImpl) requireMonitor(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error) {
	monitor, err := mr.monitorRepository.FindByID(ctx, workspaceID, id)
	if err != nil {
		return nil, &LookupError{Err: err}
	}
	if monitor == nil {
		return nil, fmt.Errorf("%w: monitor %s", ErrMonitorNotFound, id)
	}
	return monitor, nil
}

func (mr *MonitorServiceImpl) GetHeartbeats(ctx context.Context, workspaceID workspace.ID, id, probeID string, limit, page int, important *bool, reverse bool) ([]*heartbeat.Model, error) {
	if _, err := mr.requireMonitor(ctx, workspaceID, id); err != nil {
		return nil, err
	}
	return mr.heartbeatService.FindByMonitorIDAndProbeIDPaginated(ctx, id, probeID, limit, page, important, reverse)
}

func (mr *MonitorServiceImpl) GetHeartbeatsAnyWorkspace(ctx context.Context, id, probeID string, limit, page int, important *bool, reverse bool) ([]*heartbeat.Model, error) {
	return mr.heartbeatService.FindByMonitorIDAndProbeIDPaginated(ctx, id, probeID, limit, page, important, reverse)
}

func (mr *MonitorServiceImpl) RemoveProxyReference(ctx context.Context, workspaceID workspace.ID, proxyId string) ([]*Model, error) {
	var changed []*Model
	err := mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		using, err := mr.monitorRepository.FindByProxyId(ctx, workspaceID, proxyId)
		if err != nil || len(using) == 0 {
			return err
		}
		if err := mr.monitorRepository.RemoveProxyReference(ctx, workspaceID, proxyId); err != nil {
			return err
		}
		for _, m := range using {
			updated, err := mr.monitorRepository.FindByID(ctx, workspaceID, m.ID)
			if err != nil {
				return err
			}
			if updated != nil {
				changed = append(changed, updated)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}

func (mr *MonitorServiceImpl) PublishUpdated(ctx context.Context, monitors []*Model) {
	for _, m := range monitors {
		mr.publishMonitor(ctx, events.MonitorUpdated, m)
	}
}

// publishActivePageSize is how many monitors PublishActiveUpdated reads at a time
const publishActivePageSize = 200

func (mr *MonitorServiceImpl) PublishActiveUpdated(ctx context.Context, workspaceID workspace.ID) error {
	active := true
	for page := 0; ; page++ {
		monitors, err := mr.monitorRepository.FindAll(ctx, workspaceID, page, publishActivePageSize, "", &active, nil, nil, "")
		if err != nil {
			return err
		}
		mr.PublishUpdated(ctx, monitors)
		if len(monitors) < publishActivePageSize {
			return nil
		}
	}
}

func (mr *MonitorServiceImpl) FindByProxyId(ctx context.Context, workspaceID workspace.ID, proxyId string) ([]*Model, error) {
	return mr.monitorRepository.FindByProxyId(ctx, workspaceID, proxyId)
}

func (mr *MonitorServiceImpl) GetStatPoints(ctx context.Context, workspaceID workspace.ID, id, probeID string, since, until time.Time, granularity string) (*StatPointsSummaryDto, error) {
	var period stats.StatPeriod
	switch granularity {
	case "minute":
		period = stats.StatMinutely
	case "hour":
		period = stats.StatHourly
	case "day":
		period = stats.StatDaily
	default:
		return nil, fmt.Errorf("invalid granularity: %s", granularity)
	}

	// Get monitor information to pass interval for minute-level grouping
	monitor, err := mr.requireMonitor(ctx, workspaceID, id)
	if err != nil {
		return nil, err
	}

	// Use the new method that accepts monitor interval
	statsList, err := mr.statPointsService.FindStatsByMonitorIDAndTimeRangeWithInterval(ctx, id, probeID, since, until, period, monitor.Interval)
	if err != nil {
		return nil, err
	}

	points := make([]*StatPoint, 0, len(statsList))
	for _, s := range statsList {
		points = append(points, &StatPoint{
			Up:          s.Up,
			Down:        s.Down,
			Maintenance: s.Maintenance,
			Ping:        s.Ping,
			PingMin:     s.PingMin,
			PingMax:     s.PingMax,
			Timestamp:   s.Timestamp.Unix() * 1000,
		})
	}

	stats := mr.statPointsService.StatPointsSummary(statsList)

	return &StatPointsSummaryDto{
		ProbeID: probeID,
		Points:  points,
		MaxPing: stats.MaxPing,
		MinPing: stats.MinPing,
		AvgPing: stats.AvgPing,
		Uptime:  stats.Uptime,
	}, nil
}

// GetUptimeStats returns uptime percentages for 24h, 7d, 30d and 365d. A period with no Up or
// Down heartbeat is nil, not 0.
func (mr *MonitorServiceImpl) GetUptimeStats(ctx context.Context, workspaceID workspace.ID, id, probeID string) (*CustomUptimeStatsDto, error) {
	if _, err := mr.requireMonitor(ctx, workspaceID, id); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	periods := map[string]time.Duration{
		"24h":  24 * time.Hour,
		"7d":   7 * 24 * time.Hour,
		"30d":  30 * 24 * time.Hour,
		"365d": 365 * 24 * time.Hour,
	}

	uptimes := make(map[string]*float64)
	for key, duration := range periods {
		since := now.Add(-duration)
		summary, err := mr.statPointsService.Summarize(ctx, id, probeID, since, now)
		if err != nil {
			return nil, err
		}
		uptimes[key] = summary.Uptime
	}

	stats := &CustomUptimeStatsDto{
		ProbeID:    probeID,
		Uptime24h:  uptimes["24h"],
		Uptime7d:   uptimes["7d"],
		Uptime30d:  uptimes["30d"],
		Uptime365d: uptimes["365d"],
	}

	return stats, nil
}

func (mr *MonitorServiceImpl) GetUptime24hAnyWorkspace(ctx context.Context, id, probeID string) (*float64, error) {
	now := time.Now().UTC()
	summary, err := mr.statPointsService.Summarize(ctx, id, probeID, now.Add(-24*time.Hour), now)
	if err != nil {
		return nil, err
	}
	return summary.Uptime, nil
}

func (mr *MonitorServiceImpl) FindOneByPushTokenAnyWorkspace(ctx context.Context, pushToken string) (*Model, error) {
	found, err := mr.monitorRepository.FindOneByPushTokenAnyWorkspace(ctx, pushToken)
	return mr.atMinimumOne(ctx, found, err)
}

// assignPublishChunk is how many monitors AssignProbeToAll reads back at a time to announce
const assignPublishChunk = 500

// assignAttempts is how many times AssignProbeToAll is made, when the repository finds a workspace
// to hold below one it holds already (errWorkspaceBelowHeld)
const assignAttempts = 3

// MARK: AssignProbeToAllAnyWorkspace
func (mr *MonitorServiceImpl) AssignProbeToAllAnyWorkspace(ctx context.Context, probeID string, supportedTypes []string, claim func(ctx context.Context) (bool, error)) (int, error) {
	// An attempt that found a workspace to hold below one it held is rolled back, which lets go of
	// the workspaces it held, and the next one starts again in a new transaction. Inside a
	// transaction of the caller's there is none to roll back, so it is not made again.
	var changed []string
	var skipped int
	var err error
	for attempt := 1; ; attempt++ {
		changed, skipped, err = mr.assignProbeToAllOnceAnyWorkspace(ctx, probeID, supportedTypes, claim)
		if !errors.Is(err, errWorkspaceBelowHeld) || attempt == assignAttempts || dbtx.InTx(ctx) {
			break
		}
	}
	if err != nil {
		return 0, err
	}
	if skipped > 0 {
		mr.logger.Infow("Skipped the monitors that run on as many probes as their workspace allows", "probe_id", probeID, "skipped", skipped)
	}

	// Emit monitor updated events, once the assignment is committed. A monitor that can't be read
	// back is logged: the assignment is stored, and the claim that made it is spent.
	for _, ids := range chunked(changed, assignPublishChunk) {
		monitors, err := mr.FindByIDsAnyWorkspace(ctx, ids)
		if err != nil {
			mr.logger.Errorw("Failed to read the monitors a probe was assigned", "probe_id", probeID, "error", err)
			continue
		}
		for _, m := range monitors {
			mr.publishMonitor(ctx, events.MonitorUpdated, m)
		}
	}
	return len(changed), nil
}

// assignProbeToAllOnceAnyWorkspace is one attempt of AssignProbeToAll, in a transaction of its
// own: the claim, the look at the probe and the assignment
func (mr *MonitorServiceImpl) assignProbeToAllOnceAnyWorkspace(ctx context.Context, probeID string, supportedTypes []string, claim func(ctx context.Context) (bool, error)) (changed []string, skipped int, err error) {
	err = mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		if claim != nil {
			claimed, err := claim(ctx)
			if err != nil || !claimed {
				return err
			}
		}
		// One look at the probe stands in for the check of each monitor that an update makes: the
		// repository only picks monitors of the types the probe runs
		info, err := mr.findProbe(ctx, probeID)
		if err != nil {
			return err
		}
		if info == nil {
			return &InvalidProbesError{Err: fmt.Errorf("probe %q doesn't exist", probeID)}
		}
		changed, skipped, err = mr.monitorRepository.AddProbeToAllAnyWorkspace(ctx, probeID, supportedTypes)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return changed, skipped, nil
}

func (mr *MonitorServiceImpl) ResetMonitorData(ctx context.Context, workspaceID workspace.ID, id string) error {
	// First check that the monitor exists in the workspace
	if _, err := mr.requireMonitor(ctx, workspaceID, id); err != nil {
		return err
	}

	// Delete all heartbeats for this monitor
	err := mr.heartbeatService.DeleteByMonitorID(ctx, id)
	if err != nil {
		mr.logger.Errorw("Failed to delete heartbeats for monitor", "monitorID", id, "error", err)
		return fmt.Errorf("failed to delete heartbeats: %w", err)
	}

	// Delete all stats for this monitor
	err = mr.statPointsService.DeleteByMonitorID(ctx, id)
	if err != nil {
		mr.logger.Errorw("Failed to delete stats for monitor", "monitorID", id, "error", err)
		return fmt.Errorf("failed to delete stats: %w", err)
	}

	// Forget where the monitor stood on each probe, so that its next result is its first
	if err := mr.monitorRepository.ResetLocations(ctx, workspaceID, id); err != nil {
		mr.logger.Errorw("Failed to reset the locations of monitor", "monitorID", id, "error", err)
		return fmt.Errorf("failed to reset locations: %w", err)
	}

	// Reset monitor status to pending (like a fresh monitor)
	pendingStatus := shared.MonitorStatusPending
	err = mr.monitorRepository.UpdatePartial(ctx, workspaceID, id, &UpdateModel{
		ID:     &id,
		Status: &pendingStatus,
	})
	if err != nil {
		mr.logger.Errorw("Failed to reset monitor status", "monitorID", id, "error", err)
		return fmt.Errorf("failed to reset monitor status: %w", err)
	}

	mr.logger.Infow("Successfully reset monitor data", "monitorID", id)

	// Emit monitor updated event
	updatedMonitor, _ := mr.FindByID(ctx, workspaceID, id)
	if updatedMonitor != nil {
		mr.publishMonitor(ctx, events.MonitorUpdated, updatedMonitor)
	} else {
		mr.logger.Errorw("Failed to find updated monitor", "monitorID", id)
	}

	return nil
}

// RepairStoredStatusesAnyWorkspace gives every monitor, paused ones too, the status of its latest heartbeat,
// and returns how many it changed. A monitor without heartbeats is left alone. A monitor that
// fails is logged and skipped, and the errors come back joined. A cancelled ctx ends the sweep
// at once with ctx.Err() among them.
func (mr *MonitorServiceImpl) RepairStoredStatusesAnyWorkspace(ctx context.Context) (int, error) {
	repaired := 0
	var failures []error

	for page := 0; ; page++ {
		if err := ctx.Err(); err != nil {
			return repaired, errors.Join(append(failures, err)...)
		}
		monitors, err := mr.monitorRepository.FindAllAnyWorkspace(ctx, page, StatusRepairPageSize)
		if err != nil {
			mr.logger.Errorw("Failed to list monitors to repair their status", "page", page, "error", err)
			return repaired, errors.Join(append(failures, fmt.Errorf("list monitors, page %d: %w", page, err))...)
		}

		for _, m := range monitors {
			if err := ctx.Err(); err != nil {
				return repaired, errors.Join(append(failures, err)...)
			}
			changed, err := mr.repairStoredStatus(ctx, m)
			if err != nil {
				mr.logger.Errorw("Failed to repair monitor status", "monitorID", m.ID, "error", err)
				failures = append(failures, fmt.Errorf("monitor %s: %w", m.ID, err))
				continue
			}
			if changed {
				repaired++
			}
		}

		if len(monitors) < StatusRepairPageSize {
			return repaired, errors.Join(failures...)
		}
	}
}

// repairStoredStatus stores the status of the monitor's latest heartbeat when it differs. It writes
// through the repository so no event is published: the monitor did not just change status.
func (mr *MonitorServiceImpl) repairStoredStatus(ctx context.Context, m *Model) (bool, error) {
	latest, err := mr.heartbeatService.FindByMonitorIDPaginated(ctx, m.ID, 1, 0, nil, false)
	if err != nil {
		return false, err
	}
	if len(latest) == 0 || latest[0].Status == m.Status {
		return false, nil
	}

	status := latest[0].Status
	if err := mr.monitorRepository.UpdatePartialAnyWorkspace(ctx, m.ID, &UpdateModel{ID: &m.ID, Status: &status}); err != nil {
		return false, err
	}
	mr.logger.Infow("Repaired monitor status", "monitorID", m.ID, "from", m.Status, "to", status)
	return true, nil
}
