package setting

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"peekaping/internal/dbtx"
	"peekaping/internal/modules/workspace"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// WorkspaceRepository stores the settings of a workspace. A setting is read and written by its
// workspace and key.
type WorkspaceRepository interface {
	GetByKey(ctx context.Context, workspaceID workspace.ID, key string) (*Model, error)
	// SetByKey stores entity under the key, replacing what the workspace holds there
	SetByKey(ctx context.Context, workspaceID workspace.ID, key string, entity *Model) (*Model, error)
	// ReplaceByKey stores entity under the key and returns what the workspace held there, nil for
	// nothing. Within a transaction no other writer of the key can come in between, or before the
	// transaction ends.
	ReplaceByKey(ctx context.Context, workspaceID workspace.ID, key string, entity *Model) (*Model, error)
	DeleteByKey(ctx context.Context, workspaceID workspace.ID, key string) error
}

type sqlWorkspaceModel struct {
	bun.BaseModel `bun:"table:workspace_settings,alias:ws"`

	WorkspaceID string    `bun:"workspace_id,pk"`
	Key         string    `bun:"key,pk"`
	Value       string    `bun:"value,notnull"`
	Type        string    `bun:"type,notnull"`
	CreatedAt   time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt   time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

func (m *sqlWorkspaceModel) toDomain() *Model {
	return &Model{Key: m.Key, Value: m.Value, Type: m.Type, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt}
}

type SQLWorkspaceRepositoryImpl struct {
	db *bun.DB
}

func NewSQLWorkspaceRepository(db *bun.DB) WorkspaceRepository {
	return &SQLWorkspaceRepositoryImpl{db: db}
}

func (r *SQLWorkspaceRepositoryImpl) GetByKey(ctx context.Context, workspaceID workspace.ID, key string) (*Model, error) {
	return r.getByKey(ctx, workspaceID, key, false)
}

func (r *SQLWorkspaceRepositoryImpl) getByKey(ctx context.Context, workspaceID workspace.ID, key string, forUpdate bool) (*Model, error) {
	sm := new(sqlWorkspaceModel)
	q := dbtx.DB(ctx, r.db).NewSelect().Model(sm).Where("workspace_id = ?", string(workspaceID)).Where("key = ?", key)
	if forUpdate {
		q = q.For("UPDATE")
	}
	err := q.Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return sm.toDomain(), nil
}

func (r *SQLWorkspaceRepositoryImpl) SetByKey(ctx context.Context, workspaceID workspace.ID, key string, entity *Model) (*Model, error) {
	now := time.Now().UTC()
	sm := &sqlWorkspaceModel{WorkspaceID: string(workspaceID), Key: key, Value: entity.Value, Type: entity.Type, CreatedAt: now, UpdatedAt: now}
	// One statement, so two writers of the same key can't both miss the row and insert it
	_, err := dbtx.DB(ctx, r.db).NewInsert().Model(sm).
		On("CONFLICT (workspace_id, key) DO UPDATE").
		Set("value = EXCLUDED.value").
		Set("type = EXCLUDED.type").
		Set("updated_at = EXCLUDED.updated_at").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return r.GetByKey(ctx, workspaceID, key)
}

func (r *SQLWorkspaceRepositoryImpl) ReplaceByKey(ctx context.Context, workspaceID workspace.ID, key string, entity *Model) (*Model, error) {
	for {
		// The insert comes first, since only it can hold a key that has no row yet
		added, err := r.addByKey(ctx, workspaceID, key, entity)
		if added || err != nil {
			return nil, err
		}
		before, err := r.lockByKey(ctx, workspaceID, key)
		if err != nil {
			return nil, err
		}
		// Deleted after the insert found it: the key is free again
		if before == nil {
			continue
		}
		_, err = r.SetByKey(ctx, workspaceID, key, entity)
		return before, err
	}
}

// addByKey stores entity unless the workspace holds something under the key, and reports whether it did
func (r *SQLWorkspaceRepositoryImpl) addByKey(ctx context.Context, workspaceID workspace.ID, key string, entity *Model) (bool, error) {
	now := time.Now().UTC()
	sm := &sqlWorkspaceModel{WorkspaceID: string(workspaceID), Key: key, Value: entity.Value, Type: entity.Type, CreatedAt: now, UpdatedAt: now}
	res, err := dbtx.DB(ctx, r.db).NewInsert().Model(sm).On("CONFLICT (workspace_id, key) DO NOTHING").Exec(ctx)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	return rows > 0, err
}

// lockByKey reads the setting and holds its row until the transaction ends. SQLite has one writer at
// a time, so a transaction that has written holds it already.
func (r *SQLWorkspaceRepositoryImpl) lockByKey(ctx context.Context, workspaceID workspace.ID, key string) (*Model, error) {
	return r.getByKey(ctx, workspaceID, key, r.db.Dialect().Name() == dialect.PG)
}

func (r *SQLWorkspaceRepositoryImpl) DeleteByKey(ctx context.Context, workspaceID workspace.ID, key string) error {
	_, err := dbtx.DB(ctx, r.db).NewDelete().Model((*sqlWorkspaceModel)(nil)).Where("workspace_id = ?", string(workspaceID)).Where("key = ?", key).Exec(ctx)
	return err
}
