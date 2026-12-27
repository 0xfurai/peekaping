package monitor_group

import (
	"context"

	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"
)

// Repository stores monitor groups, which belong to a workspace (docs/adr/0005 section 3). Every
// method takes the workspace right after the context, filters on it, and treats another workspace's
// group as one that doesn't exist: a find returns nil, and a write that changes no row is
// ErrNotFound.
type Repository interface {
	// Create stores the group in the workspace, whatever workspace the group says
	Create(ctx context.Context, workspaceID workspace.ID, entity *Model) (*Model, error)
	FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error)
	// FindAll returns every group of the workspace, ordered by position, then newest first
	FindAll(ctx context.Context, workspaceID workspace.ID) ([]*Model, error)
	// Update stores the group's name, parent and position, and gives it a new updated_at
	Update(ctx context.Context, workspaceID workspace.ID, entity *Model) error
	// Place writes the group's parent (the place's container) and position, and nothing else
	Place(ctx context.Context, workspaceID workspace.ID, placed shared.Placed) error
	Delete(ctx context.Context, workspaceID workspace.ID, id string) error
	// LockWorkspace holds the workspace until the transaction ctx carries ends, so that two writes
	// that change the tree of groups, or its order, never run beside each other
	LockWorkspace(ctx context.Context, workspaceID workspace.ID) error
}
