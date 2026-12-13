package port

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type SessionRepository interface {
	Create(ctx context.Context, q database.Querier, session domain.Session) error
	FindByTokenHash(ctx context.Context, q database.Querier, hash []byte) (domain.Session, error)
	Touch(ctx context.Context, q database.Querier, id uuid.UUID, at time.Time) error
	Delete(ctx context.Context, q database.Querier, id uuid.UUID) error
	DeleteAllForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) error
}

type UserReader interface {
	Get(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.User, error)
}

type ResetRepository interface {
	Create(ctx context.Context, q database.Querier, reset domain.PasswordReset) error
	FindByTokenHash(ctx context.Context, q database.Querier, hash []byte) (domain.PasswordReset, error)
	MarkUsed(ctx context.Context, q database.Querier, id uuid.UUID, at time.Time) error
	DeleteUnusedForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) error
}

type UserRepository interface {
	UserReader
	FindByEmail(ctx context.Context, q database.Querier, email string) ([]domain.User, error)
	FindByEmailInTenant(ctx context.Context, q database.Querier, email, tenantSlug string) ([]domain.User, error)
	Create(ctx context.Context, q database.Querier, user domain.User) error
	UpdatePassword(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, hash string) error
	SetState(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, state string) error
	List(ctx context.Context, q database.Querier, tenantID uuid.UUID, limit, offset int) ([]domain.User, int, error)
	CountLinkedEmployees(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (int, error)
	UpdateLoginState(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, failures int, lockedUntil *time.Time) error
	ReplaceRoles(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, roleIDs []uuid.UUID) error
}
