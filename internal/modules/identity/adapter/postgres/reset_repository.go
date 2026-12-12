package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type ResetRepository struct{}

func NewResetRepository() *ResetRepository {
	return &ResetRepository{}
}

func (r *ResetRepository) Create(ctx context.Context, q database.Querier, reset domain.PasswordReset) error {
	_, err := q.Exec(ctx, `
		INSERT INTO password_resets (id, tenant_id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, reset.ID, reset.TenantID, reset.UserID, reset.TokenHash, reset.ExpiresAt)
	return err
}

func (r *ResetRepository) FindByTokenHash(ctx context.Context, q database.Querier, hash []byte) (domain.PasswordReset, error) {
	var reset domain.PasswordReset
	err := q.QueryRow(ctx, `
		SELECT id, tenant_id, user_id, token_hash, expires_at, used_at
		FROM password_resets WHERE token_hash = $1
	`, hash).Scan(&reset.ID, &reset.TenantID, &reset.UserID, &reset.TokenHash, &reset.ExpiresAt, &reset.UsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PasswordReset{}, domain.ErrInvalidResetToken
	}
	return reset, err
}

func (r *ResetRepository) MarkUsed(ctx context.Context, q database.Querier, id uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE password_resets SET used_at = $1 WHERE id = $2 AND used_at IS NULL`, at, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrInvalidResetToken
	}
	return nil
}

func (r *ResetRepository) DeleteUnusedForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) error {
	_, err := q.Exec(ctx, `DELETE FROM password_resets WHERE tenant_id = $1 AND user_id = $2 AND used_at IS NULL`, tenantID, userID)
	return err
}
