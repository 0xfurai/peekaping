package status_page

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"peekaping/internal/dbtx"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type incidentModel struct {
	bun.BaseModel `bun:"table:status_page_incidents,alias:spi"`

	ID           string     `bun:"id,pk"`
	StatusPageID string     `bun:"status_page_id,notnull"`
	Title        string     `bun:"title,notnull"`
	Message      string     `bun:"message,notnull"`
	Severity     string     `bun:"severity,notnull"`
	ResolvedAt   *time.Time `bun:"resolved_at"`
	CreatedAt    time.Time  `bun:"created_at,notnull"`
	UpdatedAt    time.Time  `bun:"updated_at,notnull"`
}

func (m *incidentModel) incident() *Incident {
	return &Incident{
		ID: m.ID, Title: m.Title, Message: m.Message, Severity: m.Severity,
		ResolvedAt: m.ResolvedAt, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

func toIncidentModel(statusPageID string, i *Incident) *incidentModel {
	return &incidentModel{
		ID: i.ID, StatusPageID: statusPageID, Title: i.Title, Message: i.Message, Severity: i.Severity,
		ResolvedAt: i.ResolvedAt, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
	}
}

type sqlIncidentRepository struct{ db *bun.DB }

func NewSQLIncidentRepository(db *bun.DB) IncidentRepository {
	return &sqlIncidentRepository{db: db}
}

func (r *sqlIncidentRepository) List(ctx context.Context, statusPageID string) ([]*Incident, error) {
	return r.list(ctx, statusPageID, func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.OrderExpr("CASE WHEN resolved_at IS NULL THEN 0 ELSE 1 END")
	})
}

func (r *sqlIncidentRepository) ListOpen(ctx context.Context, statusPageID string) ([]*Incident, error) {
	return r.list(ctx, statusPageID, func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("resolved_at IS NULL")
	})
}

func (r *sqlIncidentRepository) list(ctx context.Context, statusPageID string, narrow func(*bun.SelectQuery) *bun.SelectQuery) ([]*Incident, error) {
	var models []*incidentModel
	query := dbtx.DB(ctx, r.db).NewSelect().Model(&models).Where("status_page_id = ?", statusPageID)
	if err := narrow(query).Order("created_at DESC", "id DESC").Scan(ctx); err != nil {
		return nil, err
	}
	incidents := make([]*Incident, len(models))
	for i, m := range models {
		incidents[i] = m.incident()
	}
	return incidents, nil
}

func (r *sqlIncidentRepository) Create(ctx context.Context, statusPageID string, incident *Incident) error {
	incident.ID = uuid.NewString()
	_, err := dbtx.DB(ctx, r.db).NewInsert().Model(toIncidentModel(statusPageID, incident)).Exec(ctx)
	return err
}

func (r *sqlIncidentRepository) Update(ctx context.Context, statusPageID, id string, change *UpdateIncidentDTO, now time.Time) (*Incident, error) {
	if err := requireIncidentID(id); err != nil {
		return nil, err
	}
	m := new(incidentModel)
	query := dbtx.DB(ctx, r.db).NewUpdate().Model(m).Set("updated_at = ?", now).
		Where("id = ?", id).Where("status_page_id = ?", statusPageID)
	if change.Title != nil {
		query.Set("title = ?", *change.Title)
	}
	if change.Message != nil {
		query.Set("message = ?", *change.Message)
	}
	if change.Severity != nil {
		query.Set("severity = ?", *change.Severity)
	}
	if change.Resolved != nil {
		if *change.Resolved {
			// A resolved incident keeps the time it was resolved
			query.Set("resolved_at = COALESCE(resolved_at, ?)", now)
		} else {
			query.Set("resolved_at = NULL")
		}
	}
	err := query.Returning("*").Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIncidentNotFound
	}
	if err != nil {
		return nil, err
	}
	return m.incident(), nil
}

func (r *sqlIncidentRepository) Delete(ctx context.Context, statusPageID, id string) error {
	if err := requireIncidentID(id); err != nil {
		return err
	}
	result, err := dbtx.DB(ctx, r.db).NewDelete().Model((*incidentModel)(nil)).
		Where("id = ?", id).Where("status_page_id = ?", statusPageID).Exec(ctx)
	err = requireOneRow(result, err)
	if errors.Is(err, ErrNotFound) {
		return ErrIncidentNotFound
	}
	return err
}

// requireIncidentID answers an id that no incident can have, which PostgreSQL would refuse to compare
func requireIncidentID(id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return ErrIncidentNotFound
	}
	return nil
}
