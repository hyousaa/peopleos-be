package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type EmployeeRepository struct{}

func NewEmployeeRepository() *EmployeeRepository {
	return &EmployeeRepository{}
}

func (r *EmployeeRepository) BelongsToTenant(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM employees WHERE tenant_id = $1 AND id = $2`, tenantID, employeeID).Scan(&count)
	return count == 1, err
}

func (r *EmployeeRepository) HasActiveUser(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM employees WHERE tenant_id = $1 AND id = $2 AND user_id IS NOT NULL`, tenantID, employeeID).Scan(&count)
	return count > 0, err
}

func (r *EmployeeRepository) LinkUser(ctx context.Context, q database.Querier, tenantID, employeeID, userID uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE employees SET user_id = $1 WHERE tenant_id = $2 AND id = $3`, userID, tenantID, employeeID)
	return err
}
