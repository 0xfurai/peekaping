package monitor_group

import (
	"context"
	"slices"

	"peekaping/internal/dbtx"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/utils"

	"go.uber.org/zap"
)

// Service works on monitor groups, which belong to a workspace (docs/adr/0005 section 3). Every
// method takes the workspace right after the context, and answers ErrNotFound for a group of
// another workspace.
type Service interface {
	// FindAll returns every group of the workspace, ordered by position, then newest first
	FindAll(ctx context.Context, workspaceID workspace.ID) ([]*Model, error)
	FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error)
	Create(ctx context.Context, workspaceID workspace.ID, dto *CreateDto) (*Model, error)
	UpdatePartial(ctx context.Context, workspaceID workspace.ID, id string, dto *PartialUpdateDto) (*Model, error)
	Delete(ctx context.Context, workspaceID workspace.ID, id string) error
}

type ServiceImpl struct {
	repository Repository
	transactor dbtx.Transactor
	logger     *zap.SugaredLogger
}

func NewService(repository Repository, transactor dbtx.Transactor, logger *zap.SugaredLogger) Service {
	return &ServiceImpl{
		repository: repository,
		transactor: transactor,
		logger:     logger.Named("[monitor-group-service]"),
	}
}

func (s *ServiceImpl) FindAll(ctx context.Context, workspaceID workspace.ID) ([]*Model, error) {
	return s.repository.FindAll(ctx, workspaceID)
}

func (s *ServiceImpl) FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error) {
	groups, err := s.FindAll(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return require(groups, id)
}

// require is the group with the ID, and ErrNotFound when the workspace has none
func require(groups []*Model, id string) (*Model, error) {
	id = utils.LowerUUID(id)
	i := slices.IndexFunc(groups, func(g *Model) bool { return g.ID == id })
	if i < 0 {
		return nil, ErrNotFound
	}
	return groups[i], nil
}

// held runs fn in a transaction that holds the workspace, with every group of the workspace as it is
// while held: no other write of the tree or its order lands until the transaction ends
func (s *ServiceImpl) held(ctx context.Context, workspaceID workspace.ID, fn func(ctx context.Context, groups []*Model) error) error {
	return s.transactor.WithTx(ctx, func(ctx context.Context) error {
		if err := s.repository.LockWorkspace(ctx, workspaceID); err != nil {
			return err
		}
		groups, err := s.repository.FindAll(ctx, workspaceID)
		if err != nil {
			return err
		}
		return fn(ctx, groups)
	})
}

// parentIn is the ID of the parent a body names, which must be a group of the workspace, and "" for
// the top level
func parentIn(groups []*Model, parentID string) (string, error) {
	if parentID == "" {
		return "", nil
	}
	parent, err := require(groups, parentID)
	if err != nil {
		return "", ErrParentNotFound
	}
	return parent.ID, nil
}

// requireNoCycle refuses a parent that is the group itself or a group inside it
func requireNoCycle(groups []*Model, id, parentID string) error {
	parents := make(map[string]string, len(groups))
	for _, g := range groups {
		parents[g.ID] = g.ParentID
	}
	// The walk up ends at the top level. It visits no more groups than there are, whatever is stored.
	for range groups {
		if parentID == "" {
			return nil
		}
		if parentID == id {
			return ErrCycle
		}
		parentID = parents[parentID]
	}
	if parentID == "" {
		return nil
	}
	return ErrCycle
}

func (s *ServiceImpl) Create(ctx context.Context, workspaceID workspace.ID, dto *CreateDto) (*Model, error) {
	var created *Model
	err := s.held(ctx, workspaceID, func(ctx context.Context, groups []*Model) error {
		entity := &Model{Name: dto.Name}
		var err error
		if dto.ParentID != nil {
			if entity.ParentID, err = parentIn(groups, *dto.ParentID); err != nil {
				return err
			}
		}
		created, err = s.repository.Create(ctx, workspaceID, entity)
		return err
	})
	return created, err
}

func (s *ServiceImpl) UpdatePartial(ctx context.Context, workspaceID workspace.ID, id string, dto *PartialUpdateDto) (*Model, error) {
	err := s.held(ctx, workspaceID, func(ctx context.Context, groups []*Model) error {
		group, err := require(groups, id)
		if err != nil {
			return err
		}
		if dto.Name != nil {
			group.Name = *dto.Name
		}
		if dto.ParentID != nil {
			if err := reparent(groups, group, *dto.ParentID); err != nil {
				return err
			}
		}
		return s.repository.Update(ctx, workspaceID, group)
	})
	if err != nil {
		return nil, err
	}
	return s.FindByID(ctx, workspaceID, id)
}

// reparent moves the group into the parent. A group that changes parent is one nobody placed there.
func reparent(groups []*Model, group *Model, parentID string) error {
	parentID, err := parentIn(groups, parentID)
	if err != nil {
		return err
	}
	if parentID == group.ParentID {
		return nil
	}
	if err := requireNoCycle(groups, group.ID, parentID); err != nil {
		return err
	}
	group.ParentID, group.Position = parentID, 0
	return nil
}

func (s *ServiceImpl) Delete(ctx context.Context, workspaceID workspace.ID, id string) error {
	return s.held(ctx, workspaceID, func(ctx context.Context, groups []*Model) error {
		group, err := require(groups, id)
		if err != nil {
			return err
		}
		return s.repository.Delete(ctx, workspaceID, group.ID)
	})
}
