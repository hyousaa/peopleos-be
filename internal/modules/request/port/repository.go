package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository interface {
	ActiveVersion(ctx context.Context, q database.Querier, tenantID, definitionID uuid.UUID) (domain.Version, error)
	VersionSteps(ctx context.Context, q database.Querier, tenantID, versionID uuid.UUID) ([]domain.Step, error)

	EmployeeForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.EmployeeRef, error)
	EmployeeByID(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (domain.EmployeeRef, error)
	EmployeeForRole(ctx context.Context, q database.Querier, tenantID uuid.UUID, roleName string) (uuid.UUID, error)
	EmployeeForUserID(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (uuid.UUID, error)
	EmployeeUser(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (uuid.UUID, bool, error)
	RequesterInManagedDepartment(ctx context.Context, q database.Querier, tenantID, requesterID, managerID uuid.UUID) (bool, error)

	CreateInstance(ctx context.Context, q database.Querier, instance domain.Instance) error
	GetInstance(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Instance, error)
	UpdateInstanceStatus(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, status string) error
	ListInstances(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope, filter domain.Filter) ([]domain.Instance, int, error)

	CreateTask(ctx context.Context, q database.Querier, task domain.Task) error
	GetTask(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Task, error)
	PendingTasks(ctx context.Context, q database.Querier, tenantID, approverID uuid.UUID) ([]domain.PendingTask, error)
	DecideTask(ctx context.Context, q database.Querier, tenantID, taskID uuid.UUID, expectedVersion int, status string) (bool, error)
	AddDecision(ctx context.Context, q database.Querier, tenantID, taskID, actorID uuid.UUID, decision, comment string) error

	Transitions(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) ([]domain.Transition, error)
}
