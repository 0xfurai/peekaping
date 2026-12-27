package domain_expiry

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"peekaping/internal/dbtx"

	"github.com/uptrace/bun"
)

// Repository stores what is known of the monitors' domains, one row for each monitor
type Repository interface {
	// FindByMonitorID returns nil for a monitor whose domain was not looked at yet
	FindByMonitorID(ctx context.Context, monitorID string) (*State, error)
	// FindAllAnyWorkspace returns the state of every monitor that has one, by monitor ID
	FindAllAnyWorkspace(ctx context.Context) (map[string]*State, error)
	// Save stores the state. It does nothing for a monitor that was deleted.
	Save(ctx context.Context, state *State) error
}

type sqlModel struct {
	bun.BaseModel `bun:"table:monitor_domain_expiry,alias:mde"`

	MonitorID    string     `bun:"monitor_id,pk"`
	Domain       string     `bun:"domain,notnull"`
	ExpiresAt    *time.Time `bun:"expires_at"`
	CheckedAt    *time.Time `bun:"checked_at"`
	NextLookupAt time.Time  `bun:"next_lookup_at,notnull"`
	Reason       string     `bun:"reason,notnull"`
	NotifiedDays *int       `bun:"notified_days"`
}

func (sm *sqlModel) toState() *State {
	return &State{
		MonitorID: sm.MonitorID, Domain: sm.Domain, ExpiresAt: utc(sm.ExpiresAt), CheckedAt: utc(sm.CheckedAt),
		NextLookupAt: sm.NextLookupAt.UTC(), Reason: Reason(sm.Reason), NotifiedDays: sm.NotifiedDays,
	}
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	in := t.UTC()
	return &in
}

type SQLRepositoryImpl struct {
	db *bun.DB
}

func NewSQLRepository(db *bun.DB) Repository {
	return &SQLRepositoryImpl{db: db}
}

func (r *SQLRepositoryImpl) FindByMonitorID(ctx context.Context, monitorID string) (*State, error) {
	var sm sqlModel
	err := dbtx.DB(ctx, r.db).NewSelect().Model(&sm).Where("monitor_id = ?", monitorID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return sm.toState(), nil
}

func (r *SQLRepositoryImpl) FindAllAnyWorkspace(ctx context.Context) (map[string]*State, error) {
	var sms []*sqlModel
	if err := dbtx.DB(ctx, r.db).NewSelect().Model(&sms).Scan(ctx); err != nil {
		return nil, err
	}
	states := make(map[string]*State, len(sms))
	for _, sm := range sms {
		states[sm.MonitorID] = sm.toState()
	}
	return states, nil
}

func (r *SQLRepositoryImpl) Save(ctx context.Context, state *State) error {
	sm := &sqlModel{
		MonitorID: state.MonitorID, Domain: state.Domain, ExpiresAt: utc(state.ExpiresAt), CheckedAt: utc(state.CheckedAt),
		NextLookupAt: state.NextLookupAt.UTC(), Reason: string(state.Reason), NotifiedDays: state.NotifiedDays,
	}
	_, err := dbtx.DB(ctx, r.db).NewInsert().Model(sm).
		On("CONFLICT (monitor_id) DO UPDATE").
		Set("domain = EXCLUDED.domain").
		Set("expires_at = EXCLUDED.expires_at").
		Set("checked_at = EXCLUDED.checked_at").
		Set("next_lookup_at = EXCLUDED.next_lookup_at").
		Set("reason = EXCLUDED.reason").
		Set("notified_days = EXCLUDED.notified_days").
		Exec(ctx)
	if dbtx.IsForeignKeyViolation(err) {
		return nil
	}
	return err
}
