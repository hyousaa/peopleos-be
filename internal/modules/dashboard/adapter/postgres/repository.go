package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/dashboard/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) Headcount(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope, departmentID *uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM employees
		WHERE tenant_id = $1 AND deleted_at IS NULL AND status = 'active'
		  AND ($2::bool OR ($6::bool AND id = $3)
			OR ($4::uuid IS NOT NULL AND department_id IN (
				SELECT d.id FROM departments d WHERE d.tenant_id = $1 AND d.manager_employee_id = $4)))
		  AND ($5::uuid IS NULL OR department_id = $5)
	`, tenantID, scope.All, scope.Employee, scope.ManagedBy, departmentID, scope.Own).Scan(&count)
	return count, err
}

func (r *Repository) RequestCounts(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope) (map[string]int, error) {
	rows, err := q.Query(ctx, `
		SELECT wi.status::text, count(*)
		FROM workflow_instances wi
		LEFT JOIN employees e ON e.tenant_id = wi.tenant_id AND e.id = wi.requester_employee_id
		WHERE wi.tenant_id = $1
		  AND ($2::bool OR ($5::bool AND wi.requester_employee_id = $3)
			OR ($4::uuid IS NOT NULL AND e.department_id IN (
				SELECT d.id FROM departments d WHERE d.tenant_id = $1 AND d.manager_employee_id = $4)))
		GROUP BY wi.status::text
	`, tenantID, scope.All, scope.Employee, scope.ManagedBy, scope.Own)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

func (r *Repository) PendingCount(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM approval_tasks t
		JOIN workflow_instances wi ON wi.tenant_id = t.tenant_id AND wi.id = t.instance_id
		WHERE t.tenant_id = $1 AND t.approver_employee_id = $2 AND t.status = 'pending' AND wi.status = 'in_review'
	`, tenantID, employeeID).Scan(&count)
	return count, err
}

func (r *Repository) EmployeeForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM employees WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL`,
		tenantID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	return id, true, nil
}
