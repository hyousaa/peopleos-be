package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type BalanceRow struct {
	ID        uuid.UUID
	Remaining float64
	Version   int
	Found     bool
}

type Repository interface {
	ListTypes(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.LeaveType, error)
	CreateType(ctx context.Context, q database.Querier, leaveType domain.LeaveType) error
	UpdateType(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, name *string, annualDays *float64) error
	SoftDeleteType(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error
	CountBalancesForType(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error)

	Balances(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, year int) ([]domain.Balance, error)
	TypeByID(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.LeaveType, error)
	BalanceFor(ctx context.Context, q database.Querier, tenantID, employeeID, typeID uuid.UUID, year int) (BalanceRow, error)
	EnsureBalance(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, leaveType domain.LeaveType, year int) (BalanceRow, error)
	Debit(ctx context.Context, q database.Querier, tenantID, balanceID uuid.UUID, expectedVersion int, days float64, instanceID uuid.UUID, key string) error
	Credit(ctx context.Context, q database.Querier, tenantID, balanceID uuid.UUID, days float64, instanceID uuid.UUID, key string) error
	ApprovedOverlap(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, startDate, endDate string) (bool, error)

	History(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) ([]domain.HistoryItem, error)
	EmployeeForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (uuid.UUID, string, error)
	EmployeeUser(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (uuid.UUID, bool, error)
	DefinitionIDByName(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (uuid.UUID, error)
	InstanceForEffect(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) (uuid.UUID, []byte, error)
	InstanceForCancel(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) (domain.HistoryItem, uuid.UUID, error)
	CancelInstance(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) error
}
