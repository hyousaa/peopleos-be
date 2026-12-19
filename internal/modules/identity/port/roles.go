package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type RoleValidator interface {
	RolesByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]domain.RoleSummary, error)
	RolesForUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID][]domain.RoleSummary, error)
	AssignRoles(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, roleIDs []uuid.UUID) error
}

type RoleReader interface {
	RolesByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]domain.RoleSummary, error)
	RolesForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]domain.RoleSummary, error)
	RolesForUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID][]domain.RoleSummary, error)
	PermissionsForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error)
}
