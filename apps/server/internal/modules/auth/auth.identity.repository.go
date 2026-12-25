package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"peekaping/internal/dbtx"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// IdentityRepository stores which account belongs to which user of an SSO provider. Every method
// joins the transaction its ctx carries.
type IdentityRepository interface {
	// FindUserID returns the ID of the account linked to the provider's user, or "" for none
	FindUserID(ctx context.Context, issuer, subject string) (string, error)
	// Link links the account to the provider's user. An account has one identity per provider: a
	// new subject replaces the earlier one, and replaced says that it did.
	Link(ctx context.Context, userID, issuer, subject string) (replaced bool, err error)
}

type identityModel struct {
	bun.BaseModel `bun:"table:user_identities,alias:i"`

	ID        string    `bun:"id,pk"`
	UserID    string    `bun:"user_id,notnull"`
	Issuer    string    `bun:"issuer,notnull"`
	Subject   string    `bun:"subject,notnull"`
	CreatedAt time.Time `bun:"created_at,notnull"`
}

type SQLIdentityRepository struct {
	db *bun.DB
}

func NewSQLIdentityRepository(db *bun.DB) IdentityRepository {
	return &SQLIdentityRepository{db: db}
}

func (r *SQLIdentityRepository) FindUserID(ctx context.Context, issuer, subject string) (string, error) {
	var userID string
	err := dbtx.DB(ctx, r.db).NewSelect().Model((*identityModel)(nil)).Column("user_id").
		Where("issuer = ?", issuer).Where("subject = ?", subject).Scan(ctx, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return userID, err
}

func (r *SQLIdentityRepository) Link(ctx context.Context, userID, issuer, subject string) (bool, error) {
	res, err := dbtx.DB(ctx, r.db).NewDelete().Model((*identityModel)(nil)).
		Where("user_id = ?", userID).Where("issuer = ?", issuer).Exec(ctx)
	if err != nil {
		return false, err
	}
	removed, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	_, err = dbtx.DB(ctx, r.db).NewInsert().Model(&identityModel{
		ID: uuid.NewString(), UserID: userID, Issuer: issuer, Subject: subject, CreatedAt: time.Now().UTC(),
	}).Exec(ctx)
	return removed > 0, err
}
