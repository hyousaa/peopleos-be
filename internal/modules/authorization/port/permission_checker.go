package port

import (
	"context"

	"github.com/google/uuid"
)

type PermissionChecker interface {
	PermissionsForUser(ctx context.Context, tenantID, userID uuid.UUID) (map[string]struct{}, error)
}
