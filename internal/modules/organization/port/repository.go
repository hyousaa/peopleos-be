package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository interface {
	ListDepartments(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Department, error)
	GetDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Department, error)
	CreateDepartment(ctx context.Context, q database.Querier, department domain.Department) error
	RenameDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, name string) error
	SetDepartmentParent(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, parentID *uuid.UUID) error
	SetDepartmentManager(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, managerID *uuid.UUID) error
	SoftDeleteDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error
	CountActiveEmployeesInDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error)
	CountChildDepartments(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error)

	ListPositions(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Position, error)
	GetPosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Position, error)
	CreatePosition(ctx context.Context, q database.Querier, position domain.Position) error
	RenamePosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, title string) error
	SoftDeletePosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error
	CountEmployeesInPosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error)

	EmployeeExists(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error)
}
