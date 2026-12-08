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
