// Package monitor_group holds monitor groups (PP-40): named collections in a workspace that hold
// monitors and other groups.
package monitor_group

import (
	"errors"
	"time"

	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace/workspaceid"
)

// ErrNotFound is a group that isn't in the workspace of the request: it doesn't exist, or it
// belongs to another workspace, and the caller can't tell which (docs/adr/0005 section 8)
var ErrNotFound = errors.New("monitor group not found")

// ErrParentNotFound is a parent group, named in a body, that isn't in the workspace
var ErrParentNotFound = errors.New("parent monitor group not found")

// ErrCycle is a move that would put a group inside itself
var ErrCycle = errors.New("a group can't be put inside itself or inside a group within it")

type Model struct {
	ID string `json:"id"`
	// WorkspaceID is the workspace the group belongs to. It is stored with the group and read back
	// with it, never taken from a request body, and it is not part of the API's answer.
	WorkspaceID workspaceid.ID `json:"-"`
	Name        string         `json:"name"`
	ParentID    string         `json:"parent_id" doc:"The group this one sits in, empty at the top level"`
	// Position is the place among the groups of the same parent: 0 is a group nobody placed
	Position int `json:"position" doc:"The place among the groups of the same parent. Groups are ordered by position and then newest first; 0 is a group nobody has placed."`
	// Status and the counts aren't stored: the service fills them in from the group's monitors
	Status              *shared.MonitorStatus `json:"status" nullable:"true" doc:"The worst status among the running monitors of the group and the groups inside it: 0 Down, then 2 Pending, 3 Maintenance, 1 Up. Null when no monitor in it is running."`
	MonitorCount        int                   `json:"monitor_count" doc:"The monitors in the group and the groups inside it"`
	RunningMonitorCount int                   `json:"running_monitor_count" doc:"Those of monitor_count that run: active, of a type that is on and within the workspace's limit"`
	CreatedAt           time.Time             `json:"created_at"`
	UpdatedAt           time.Time             `json:"updated_at"`
}
