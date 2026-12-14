package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository interface {
	List(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope, filter domain.Filter) ([]domain.Employee, int, error)
	Get(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Employee, error)
	FindByUserID(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.Employee, error)
	Create(ctx context.Context, q database.Querier, employee domain.Employee) error
	CreateEmploymentHistory(ctx context.Context, q database.Querier, employee domain.Employee) error
	DepartmentExists(ctx context.Context, q database.Querier, tenantID, departmentID uuid.UUID) (bool, error)
	PositionExists(ctx context.Context, q database.Querier, tenantID, positionID uuid.UUID) (bool, error)
	EmployeeExists(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error)
	DepartmentManagedBy(ctx context.Context, q database.Querier, tenantID, departmentID, managerID uuid.UUID) (bool, error)
	History(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) ([]domain.HistoryEntry, error)
}
