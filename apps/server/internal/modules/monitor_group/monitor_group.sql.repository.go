package monitor_group

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"peekaping/internal/dbtx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type sqlModel struct {
	bun.BaseModel `bun:"table:monitor_groups,alias:mg"`

	ID string `bun:"id,pk"`
	// WorkspaceID is set when the group is created and never changes
	WorkspaceID string `bun:"workspace_id,notnull"`
	// ParentID is NULL at the top level
	ParentID  *string   `bun:"parent_id"`
	Name      string    `bun:"name,notnull"`
	Position  int       `bun:"position,notnull"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

func toDomainModelFromSQL(sm *sqlModel) *Model {
	model := &Model{
		ID:          sm.ID,
		WorkspaceID: workspace.ID(sm.WorkspaceID),
		Name:        sm.Name,
		Position:    sm.Position,
		CreatedAt:   sm.CreatedAt,
		UpdatedAt:   sm.UpdatedAt,
	}
	if sm.ParentID != nil {
		model.ParentID = *sm.ParentID
	}
	return model
}

// nullable is the ID, or nil for none, which the database stores as NULL
func nullable(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

type SQLRepositoryImpl struct {
	db *bun.DB
}

func NewSQLRepository(db *bun.DB) Repository {
	return &SQLRepositoryImpl{db: db}
}

func (r *SQLRepositoryImpl) Create(ctx context.Context, workspaceID workspace.ID, entity *Model) (*Model, error) {
	now := time.Now().UTC()
	sm := &sqlModel{
		ID:          uuid.NewString(),
		WorkspaceID: string(workspaceID), // whatever the group says
		ParentID:    nullable(entity.ParentID),
		Name:        entity.Name,
		Position:    entity.Position,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if _, err := dbtx.DB(ctx, r.db).NewInsert().Model(sm).Exec(ctx); err != nil {
		return nil, err
	}
	return toDomainModelFromSQL(sm), nil
}

func (r *SQLRepositoryImpl) FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error) {
	// An ID that isn't a UUID is no group's, and PostgreSQL fails the query on it
	if uuid.Validate(id) != nil {
		return nil, nil
	}
	sm := new(sqlModel)
	err := dbtx.DB(ctx, r.db).NewSelect().Model(sm).
		Where("id = ?", id).Where("workspace_id = ?", string(workspaceID)).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDomainModelFromSQL(sm), nil
}

func (r *SQLRepositoryImpl) FindAll(ctx context.Context, workspaceID workspace.ID) ([]*Model, error) {
	var sms []*sqlModel
	err := dbtx.DB(ctx, r.db).NewSelect().Model(&sms).
		Where("workspace_id = ?", string(workspaceID)).
		Order("position ASC", "created_at DESC", "id DESC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	models := make([]*Model, len(sms))
	for i, sm := range sms {
		models[i] = toDomainModelFromSQL(sm)
	}
	return models, nil
}

func (r *SQLRepositoryImpl) Update(ctx context.Context, workspaceID workspace.ID, entity *Model) error {
	result, err := dbtx.DB(ctx, r.db).NewUpdate().Model((*sqlModel)(nil)).
		Set("name = ?", entity.Name).
		Set("parent_id = ?", nullable(entity.ParentID)).
		Set("position = ?", entity.Position).
		Set("updated_at = ?", time.Now().UTC()).
		Where("id = ?", entity.ID).Where("workspace_id = ?", string(workspaceID)).
		Exec(ctx)
	return requireOneRow(result, err)
}

func (r *SQLRepositoryImpl) Place(ctx context.Context, workspaceID workspace.ID, placed shared.Placed) error {
	result, err := dbtx.DB(ctx, r.db).NewUpdate().Model((*sqlModel)(nil)).
		Set("parent_id = ?", nullable(placed.Container)).
		Set("position = ?", placed.Position).
		Where("id = ?", placed.ID).Where("workspace_id = ?", string(workspaceID)).
		Exec(ctx)
	return requireOneRow(result, err)
}

func (r *SQLRepositoryImpl) Delete(ctx context.Context, workspaceID workspace.ID, id string) error {
	result, err := dbtx.DB(ctx, r.db).NewDelete().Model((*sqlModel)(nil)).
		Where("id = ?", id).Where("workspace_id = ?", string(workspaceID)).Exec(ctx)
	return requireOneRow(result, err)
}

func (r *SQLRepositoryImpl) LockWorkspace(ctx context.Context, workspaceID workspace.ID) error {
	return limits.LockWorkspace(ctx, r.db, workspaceID)
}

// requireOneRow turns a write that changed no row into ErrNotFound
func requireOneRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
