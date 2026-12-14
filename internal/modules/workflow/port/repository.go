package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository interface {
	ListDefinitions(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Definition, error)
	FindDefinitionByName(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (domain.Definition, error)
	GetDefinition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Definition, error)
	CreateDefinition(ctx context.Context, q database.Querier, definition domain.Definition) error

	ListVersions(ctx context.Context, q database.Querier, tenantID, definitionID uuid.UUID) ([]domain.Version, error)
	GetVersionByNumber(ctx context.Context, q database.Querier, tenantID, definitionID uuid.UUID, number int) (domain.Version, error)
	NextVersionNumber(ctx context.Context, q database.Querier, definitionID uuid.UUID) (int, error)
	StepsForVersion(ctx context.Context, q database.Querier, tenantID, versionID uuid.UUID) ([]domain.Step, error)
	CreateVersion(ctx context.Context, q database.Querier, version domain.Version) error
	ActivateVersion(ctx context.Context, q database.Querier, tenantID, definitionID, versionID uuid.UUID) error

	RoleActive(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (bool, error)
	UserExists(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (bool, error)
}
