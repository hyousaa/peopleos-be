package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type RoleRepository interface {
	List(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Role, error)
	Get(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Role, error)
	Create(ctx context.Context, q database.Querier, role domain.Role) error
	Update(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, isActive bool) error
	Rename(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, name string) error
	Delete(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error
	ReplacePermissions(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, permissionIDs []uuid.UUID) error
	PermissionsForRole(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) ([]string, error)
	CountUserAssignments(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error)
	PermissionIDs(ctx context.Context, q database.Querier) (map[string]uuid.UUID, error)
}
