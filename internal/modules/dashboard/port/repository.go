package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/dashboard/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository interface {
	Headcount(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope, departmentID *uuid.UUID) (int, error)
	RequestCounts(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope) (map[string]int, error)
	PendingCount(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (int, error)
	EmployeeForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (uuid.UUID, bool, error)
}
