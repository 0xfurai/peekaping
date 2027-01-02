package monitor

import (
	"context"

	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"
)

// MonitorRepository stores monitors, which belong to a workspace (docs/adr/0005 section 3).
//
// A method that serves a workspace's request takes the workspace right after the context. It reads
// the workspace's monitors only, and a write to a monitor of another workspace matches no row and
// is reported as ErrMonitorNotFound.
//
// A method whose name ends in AnyWorkspace reads or writes across workspaces, for the paths that
// run for the whole install: the scheduler, the push endpoint, the probe protocol, notifications,
// public status pages and badges, /metrics, the usage ping and the jobs at startup. Each one sits
// next to its scoped twin, and a new caller needs a reason in review.
type MonitorRepository interface {
	Create(ctx context.Context, workspaceID workspace.ID, monitor *Model) (*Model, error)
	FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error)
	FindByIDAnyWorkspace(ctx context.Context, id string) (*Model, error)
	// FindWorkspaceIDAnyWorkspace returns the workspace the monitor is in, and false when there is
	// no such monitor. It reads that one column, for the paths that only route by workspace, such
	// as the websocket. A monitor never changes workspace.
	FindWorkspaceIDAnyWorkspace(ctx context.Context, id string) (workspace.ID, bool, error)
	FindByIDs(ctx context.Context, workspaceID workspace.ID, ids []string) ([]*Model, error)
	FindByIDsAnyWorkspace(ctx context.Context, ids []string) ([]*Model, error)
	FindAll(
		ctx context.Context,
		workspaceID workspace.ID,
		page int,
		limit int,
		q string,
		active *bool,
		status *int,
		tagIds []string,
		monitorType string,
	) ([]*Model, error)
	// FindAllInGroup is FindAll of the monitors of one group, or of the ungrouped ones when groupID
	// is empty, ordered by position and then newest first
	FindAllInGroup(
		ctx context.Context,
		workspaceID workspace.ID,
		groupID string,
		page int,
		limit int,
		q string,
		active *bool,
		status *int,
		tagIds []string,
		monitorType string,
	) ([]*Model, error)
	// GroupInWorkspace is whether the monitor group exists and belongs to the workspace
	GroupInWorkspace(ctx context.Context, workspaceID workspace.ID, groupID string) (bool, error)
	// FindPlaced returns where every monitor of the group, or every ungrouped one when groupID is
	// empty, is placed, ordered by position and then newest first
	FindPlaced(ctx context.Context, workspaceID workspace.ID, groupID string) ([]shared.Placed, error)
	// FindGroupMembers returns the monitors of the workspace that are in a group, with only what a
	// group's status and counts are made of: ID, WorkspaceID, GroupID, Type, Active, Status,
	// TypeDisabled and OverLimit. It reads no probes, so it costs little however many there are.
	FindGroupMembers(ctx context.Context, workspaceID workspace.ID) ([]*Model, error)
	// Place writes the monitor's group and position, and nothing else: updated_at stays
	Place(ctx context.Context, workspaceID workspace.ID, placed shared.Placed) error
	// FindAllAnyWorkspace returns a page of every monitor of the install, paused ones included
	FindAllAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error)
	FindActiveAnyWorkspace(ctx context.Context) ([]*Model, error)
	FindActivePaginatedAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error)
	// FindDomainExpiryPaginatedAnyWorkspace returns a page of the active monitors that have the
	// domain expiry notifications on, without those that don't run
	FindDomainExpiryPaginatedAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error)
	// FindActiveByProbeAnyWorkspace returns a page of the active monitors the probe runs. A probe
	// belongs to the install, so it runs the monitors of every workspace.
	FindActiveByProbeAnyWorkspace(ctx context.Context, probeID string, page int, limit int) ([]*Model, error)
	// AddProbeToAllAnyWorkspace adds the probe to every monitor of the install that isn't a push
	// monitor, of one of the types (every type when there are none), and doesn't run on it yet,
	// and returns the ids of the monitors it changed. A changed monitor has a new updated_at, and
	// one that had no probe rows, and so ran on the local probe, gets that row as well. A monitor
	// that runs on as many probes as its workspace's limit allows (PP-160) is skipped, and the
	// second value counts those. Call it in a transaction: the rows are many. It holds the
	// workspaces with a probe limit in id order, and ends with errWorkspaceBelowHeld when it finds
	// one to hold below one it holds: the caller rolls back and calls it again.
	AddProbeToAllAnyWorkspace(ctx context.Context, probeID string, supportedTypes []string) ([]string, int, error)
	// LockWorkspace holds the workspace until the transaction ctx carries ends, so that a count
	// against one of its limits and the write that follows see no other such write beside them
	// (limits.LockWorkspace)
	LockWorkspace(ctx context.Context, workspaceID workspace.ID) error
	// CountActive is how many active monitors the workspace has
	CountActive(ctx context.Context, workspaceID workspace.ID) (int, error)
	// LockMonitor holds the monitor's row until the transaction ctx carries ends, so that a read of
	// the monitor after it is the monitor as the next write finds it: no other write that holds the
	// row lands between. PostgreSQL holds the row (PP-369); SQLite has one writer at a time, and holds
	// nothing here. A monitor that isn't there, or is in another workspace, holds nothing.
	// changesKey says the write sets a column with a unique index (the push token): PostgreSQL takes
	// the stronger lock for such a write, so the hold is that one from the start, as a hold raised
	// later can deadlock with a write that refers to the monitor.
	LockMonitor(ctx context.Context, workspaceID workspace.ID, id string, changesKey bool) error
	// LockMonitorAnyWorkspace is LockMonitor for background work, which knows the monitor by its id alone
	LockMonitorAnyWorkspace(ctx context.Context, id string, changesKey bool) error
	// UpdateFull takes the icon separately because Model.Icon cannot distinguish
	// an omitted icon (leave the column alone) from an empty one (clear it).
	UpdateFull(ctx context.Context, workspaceID workspace.ID, id string, monitor *Model, icon *string) error
	UpdatePartial(ctx context.Context, workspaceID workspace.ID, id string, monitor *UpdateModel) error
	// UpdatePartialAnyWorkspace is UpdatePartial for background work, which knows the monitor by its
	// id alone. A monitor that is gone is not an error.
	UpdatePartialAnyWorkspace(ctx context.Context, id string, monitor *UpdateModel) error
	Delete(ctx context.Context, workspaceID workspace.ID, id string) error
	// RemoveProxyReference clears the proxy from the workspace's monitors that use it, which get a
	// new updated_at
	RemoveProxyReference(ctx context.Context, workspaceID workspace.ID, proxyId string) error
	// ProxyInWorkspace is whether the proxy exists and belongs to the workspace
	ProxyInWorkspace(ctx context.Context, workspaceID workspace.ID, proxyID string) (bool, error)
	FindByProxyId(ctx context.Context, workspaceID workspace.ID, proxyId string) ([]*Model, error)
	FindOneByPushTokenAnyWorkspace(ctx context.Context, pushToken string) (*Model, error)
	// RecordLocationAnyWorkspace stores what a result left on the monitor's row for the probe that
	// ran it, then calls judge with the monitor's last recorded status and its rows from just
	// before and just after, and records the status judge returns as the monitor's (nil clears
	// it). All of it happens with the monitor held, so two results of one monitor see one another
	// in turn: each one's recorded status is what the other's judge returned. A monitor without a
	// row for the probe has nothing stored on the row, and one without rows is judged on none. A monitor
	// of a suspended workspace has nothing stored and nothing judged: shared.ErrWorkspaceSuspended. So does
	// a monitor of a disabled type: shared.ErrMonitorTypeDisabled, and a result made when the
	// monitor had another type does: shared.ErrMonitorTypeChanged.
	RecordLocationAnyWorkspace(ctx context.Context, monitorID string, state shared.LocationState, judge func(shared.LocationJudgement) *shared.MonitorStatus) error
	// ResetLocations forgets where the monitor stood: its probes' rows lose their state and the
	// monitor loses its recorded status, so that its next result is its first. It is
	// ErrMonitorNotFound for a monitor of another workspace.
	ResetLocations(ctx context.Context, workspaceID workspace.ID, monitorID string) error
}
