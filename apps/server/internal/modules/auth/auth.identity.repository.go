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
	// FindLink returns the ID of the link the account has to a user of the provider, or "" for none
	FindLink(ctx context.Context, userID, issuer string) (string, error)
	// Link links the account to the provider's user. An account has one link per provider, so the
	// one it has now is named by its ID in replaces. When the account has another one by then, or
	// the provider's user has, the link is refused with a unique violation.
	Link(ctx context.Context, userID, issuer, subject, replaces string) error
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

func (r *SQLIdentityRepository) FindLink(ctx context.Context, userID, issuer string) (string, error) {
	var id string
	err := dbtx.DB(ctx, r.db).NewSelect().Model((*identityModel)(nil)).Column("id").
		Where("user_id = ?", userID).Where("issuer = ?", issuer).Scan(ctx, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (r *SQLIdentityRepository) Link(ctx context.Context, userID, issuer, subject, replaces string) error {
	if replaces != "" {
		_, err := dbtx.DB(ctx, r.db).NewDelete().Model((*identityModel)(nil)).
			Where("id = ?", replaces).Where("user_id = ?", userID).Exec(ctx)
		if err != nil {
			return err
		}
	}
	_, err := dbtx.DB(ctx, r.db).NewInsert().Model(&identityModel{
		ID: uuid.NewString(), UserID: userID, Issuer: issuer, Subject: subject, CreatedAt: time.Now().UTC(),
	}).Exec(ctx)
	return err
}
