package bruteforce

import (
	"context"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// sqlModel represents the database model for login state
type sqlModel struct {
	bun.BaseModel `bun:"table:login_state,alias:ls"`

	Key         string     `bun:"key,pk"`
	FailCount   int        `bun:"fail_count,notnull"`
	FirstFailAt time.Time  `bun:"first_fail_at,notnull"`
	LockedUntil *time.Time `bun:"locked_until,nullzero"`
}

func toDomainModel(sm *sqlModel) *Model {
	return &Model{
		Key:         sm.Key,
		FailCount:   sm.FailCount,
		FirstFailAt: sm.FirstFailAt,
		LockedUntil: sm.LockedUntil,
	}
}

func toSQLModel(m *Model) *sqlModel {
	return &sqlModel{
		Key:         m.Key,
		FailCount:   m.FailCount,
		FirstFailAt: m.FirstFailAt,
		LockedUntil: m.LockedUntil,
	}
}

type SQLRepositoryImpl struct {
	db *bun.DB
}

func NewSQLRepository(db *bun.DB) Repository {
	return &SQLRepositoryImpl{db: db}
}

// FindByKey retrieves login state by key
func (r *SQLRepositoryImpl) FindByKey(ctx context.Context, key string) (*Model, error) {
	var sm sqlModel
	err := r.db.NewSelect().
		Model(&sm).
		Where("key = ?", key).
		Scan(ctx)

	if err != nil {
		if err.Error() == "sql: no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return toDomainModel(&sm), nil
}

// Create creates a new login state record
func (r *SQLRepositoryImpl) Create(ctx context.Context, model *Model) (*Model, error) {
	sm := toSQLModel(model)
	_, err := r.db.NewInsert().Model(sm).Exec(ctx)
	if err != nil {
		return nil, err
	}
	return toDomainModel(sm), nil
}

// Update updates an existing login state record
func (r *SQLRepositoryImpl) Update(ctx context.Context, key string, updateModel *UpdateModel) error {
	query := r.db.NewUpdate().
		Model((*sqlModel)(nil)).
		Where("key = ?", key)

	if updateModel.FailCount != nil {
		query = query.Set("fail_count = ?", *updateModel.FailCount)
	}
	if updateModel.FirstFailAt != nil {
		query = query.Set("first_fail_at = ?", *updateModel.FirstFailAt)
	}
	if updateModel.LockedUntil != nil {
		query = query.Set("locked_until = ?", *updateModel.LockedUntil)
	}

	_, err := query.Exec(ctx)
	return err
}

// Delete removes a login state record
func (r *SQLRepositoryImpl) Delete(ctx context.Context, key string) error {
	_, err := r.db.NewDelete().
		Model((*sqlModel)(nil)).
		Where("key = ?", key).
		Exec(ctx)
	return err
}

// IsLocked checks if a key is currently locked
func (r *SQLRepositoryImpl) IsLocked(ctx context.Context, key string) (bool, time.Time, error) {
	var sm sqlModel
	err := r.db.NewSelect().
		Model(&sm).
		Where("key = ? AND locked_until > ?", key, time.Now()).
		Scan(ctx)

	if err != nil {
		if err.Error() == "sql: no rows in result set" {
			return false, time.Time{}, nil
		}
		return false, time.Time{}, err
	}

	if sm.LockedUntil != nil {
		return true, *sm.LockedUntil, nil
	}

	return false, time.Time{}, nil
}

// OnFailure atomically handles failure logic with window and locking
func (r *SQLRepositoryImpl) OnFailure(ctx context.Context, key string, now time.Time, window time.Duration, max int, lockout time.Duration) (bool, time.Time, error) {
	var locked bool
	var until time.Time

	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Make sure the row exists before the locked read. Two first failures for
		// a new key would otherwise both find no row and both insert, and the
		// second insert would fail on the primary key. The row is a placeholder
		// with a zero count: the update below turns it into the first failure.
		if err := insertPlaceholder(ctx, tx, key, now); err != nil {
			return err
		}
		var sm sqlModel
		query := tx.NewSelect().
			Model(&sm).
			Where("key = ?", key)
		// SQLite has no FOR UPDATE. It doesn't need one: the app opens SQLite
		// with a single connection, so this transaction already runs alone.
		if r.db.Dialect().Name() != dialect.SQLite {
			query = query.For("UPDATE")
		}
		if err := query.Scan(ctx); err != nil {
			return err
		}

		windowStart := now.Add(-window)

		// A new key (the placeholder), or the first failure outside the window, starts over
		if sm.FailCount == 0 || sm.FirstFailAt.Before(windowStart) {
			sm = sqlModel{
				Key:         key,
				FailCount:   1,
				FirstFailAt: now,
				LockedUntil: nil,
			}
		} else {
			// Within window, increment counter
			sm.FailCount++
		}

		// Check if we need to lock
		if sm.FailCount >= max {
			lockUntil := now.Add(lockout)
			sm.LockedUntil = &lockUntil
			locked = true
			until = lockUntil
		}

		_, err := tx.NewUpdate().
			Model(&sm).
			Where("key = ?", key).
			Exec(ctx)

		return err
	})

	return locked, until, err
}

// DeleteExpired deletes the rows the guard would treat as a fresh key anyway, in one statement.
// It reads a row the way OnFailure and IsLocked do: the failure window is over when first_fail_at
// is before now minus the window (OnFailure starts over on that), and a lock runs while
// locked_until is after now. It scans the table once an hour: no index serves the window test,
// which depends on the kind of key, and the one on locked_until would not narrow it. The first
// run after an upgrade deletes the whole backlog of expired rows in one statement.
func (r *SQLRepositoryImpl) DeleteExpired(ctx context.Context, now time.Time, ipWindow, accountWindow time.Duration) (int64, error) {
	res, err := r.db.NewDelete().
		Model((*sqlModel)(nil)).
		Where("locked_until IS NULL OR locked_until <= ?", now).
		Where("(substr(key, 1, ?) = ? AND first_fail_at < ?) OR (substr(key, 1, ?) <> ? AND first_fail_at < ?)",
			len(accountKeyPrefix), accountKeyPrefix, now.Add(-accountWindow),
			len(accountKeyPrefix), accountKeyPrefix, now.Add(-ipWindow)).
		Exec(ctx)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// insertPlaceholder adds the key's row with a zero count when there is none,
// and leaves an existing row's values alone. OnFailure always updates the row
// in the same transaction, so a zero count never outlives it: it only tells
// OnFailure that the key has no failures yet.
//
// The conflict clause updates the key to itself, a no-op that still takes the
// row lock on PostgreSQL. A plain DO NOTHING would not lock the existing row,
// so a Reset could delete it before the locked read, which would then find no
// row. With the lock, the delete waits until this transaction ends.
func insertPlaceholder(ctx context.Context, tx bun.Tx, key string, now time.Time) error {
	placeholder := sqlModel{Key: key, FailCount: 0, FirstFailAt: now}
	_, err := tx.NewInsert().Model(&placeholder).On("CONFLICT (key) DO UPDATE SET key = EXCLUDED.key").Exec(ctx)
	return err
}
