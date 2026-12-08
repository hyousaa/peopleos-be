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

type SessionRepository struct{}

func NewSessionRepository() *SessionRepository {
	return &SessionRepository{}
}

func (r *SessionRepository) Create(ctx context.Context, q database.Querier, s domain.Session) error {
	_, err := q.Exec(ctx, `
		INSERT INTO sessions (id, tenant_id, user_id, token_hash, created_at, last_seen_at, expires_at, ip)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, s.ID, s.TenantID, s.UserID, s.TokenHash, s.CreatedAt, s.LastSeenAt, s.ExpiresAt, s.IP)
	return err
}

func (r *SessionRepository) FindByTokenHash(ctx context.Context, q database.Querier, hash []byte) (domain.Session, error) {
	var s domain.Session
	err := q.QueryRow(ctx, `
		SELECT id, tenant_id, user_id, token_hash, created_at, last_seen_at, expires_at
		FROM sessions WHERE token_hash = $1
	`, hash).Scan(&s.ID, &s.TenantID, &s.UserID, &s.TokenHash, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Session{}, domain.ErrSessionNotFound
	}
	return s, err
}

func (r *SessionRepository) Touch(ctx context.Context, q database.Querier, id uuid.UUID, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE sessions SET last_seen_at = $1 WHERE id = $2`, at, id)
	return err
}

func (r *SessionRepository) Delete(ctx context.Context, q database.Querier, id uuid.UUID) error {
	_, err := q.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, id)
	return err
}

func (r *SessionRepository) DeleteAllForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) error {
	_, err := q.Exec(ctx, `DELETE FROM sessions WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID)
	return err
}

func (r *SessionRepository) Get(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.User, error) {
	var user domain.User
	err := q.QueryRow(ctx, `SELECT id, tenant_id, email, state::text FROM users WHERE tenant_id = $1 AND id = $2`, tenantID, userID).
		Scan(&user.ID, &user.TenantID, &user.Email, &user.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, errors.New("user not found")
	}
	return user, err
}
