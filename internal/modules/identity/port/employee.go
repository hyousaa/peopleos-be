package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type EmployeeRepository interface {
	BelongsToTenant(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error)
	HasActiveUser(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error)
	LinkUser(ctx context.Context, q database.Querier, tenantID, employeeID, userID uuid.UUID) error
}
