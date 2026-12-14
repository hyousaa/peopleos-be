package port

import (
	"context"

	"github.com/google/uuid"
)

type ScopeReader interface {
	ScopesFor(ctx context.Context, tenantID, userID uuid.UUID, permission string) ([]string, error)
}
