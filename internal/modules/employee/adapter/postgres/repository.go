package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

const employeeColumns = `id, tenant_id, employee_number, work_email, full_name, department_id, position_id,
	manager_id, user_id, status::text, hired_on`

func scanEmployee(row pgx.Row) (domain.Employee, error) {
	var employee domain.Employee
	err := row.Scan(&employee.ID, &employee.TenantID, &employee.Number, &employee.WorkEmail, &employee.FullName,
		&employee.DepartmentID, &employee.PositionID, &employee.ManagerID, &employee.UserID, &employee.Status, &employee.HiredOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Employee{}, domain.ErrEmployeeNotFound
	}
	return employee, err
}

const scopePredicate = `($1::bool
	OR user_id = $2
	OR ($3::uuid IS NOT NULL AND department_id IN (
		SELECT d.id FROM departments d WHERE d.tenant_id = $4 AND d.manager_employee_id = $3)))`

type scopeArgs struct {
	tenant    uuid.UUID
	all       bool
	ownUserID *uuid.UUID
	managedBy *uuid.UUID
}

func (r *Repository) List(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope, filter domain.Filter) ([]domain.Employee, int, error) {
	args := scopeArgs{tenant: tenantID, all: scope.All, managedBy: scope.ManagedBy}
	var ownUserID *uuid.UUID
	if scope.OwnEmployeeID != nil {
		// The own scope pins the caller's employee row through its user link.
		employee, err := r.Get(ctx, q, tenantID, *scope.OwnEmployeeID)
		if err != nil {
			return nil, 0, err
		}
		ownUserID = employee.UserID
		args.ownUserID = ownUserID
		if scope.ManagedBy == nil {
			args.managedBy = nil
		}
	}
	search := ""
	if filter.Query != "" {
		search = "%" + strings.ToLower(filter.Query) + "%"
	}
	status := filter.Status
	department := filter.DepartmentID

	const where = `WHERE tenant_id = $4 AND deleted_at IS NULL AND ` + scopePredicate + `
		AND ($5::uuid IS NULL OR department_id = $5)
		AND ($6 = '' OR status::text = $6)
		AND ($7 = '' OR lower(full_name) LIKE $7 OR lower(work_email) LIKE $7)`

	countQuery := `SELECT count(*) FROM employees ` + where
	var total int
	if err := q.QueryRow(ctx, countQuery, args.all, args.ownUserID, args.managedBy, args.tenant, department, status, search).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQuery := `SELECT ` + employeeColumns + ` FROM employees ` + where + ` ORDER BY lower(full_name) LIMIT $8 OFFSET $9`
	rows, err := q.Query(ctx, listQuery, args.all, args.ownUserID, args.managedBy, args.tenant, department, status, search, filter.PerPage, (filter.Page-1)*filter.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var employees []domain.Employee
	for rows.Next() {
		employee, err := scanEmployee(rows)
		if err != nil {
			return nil, 0, err
		}
		employees = append(employees, employee)
	}
	return employees, total, rows.Err()
}

func (r *Repository) Get(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Employee, error) {
	return scanEmployee(q.QueryRow(ctx, `SELECT `+employeeColumns+` FROM employees
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id))
}

func (r *Repository) FindByUserID(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.Employee, error) {
	return scanEmployee(q.QueryRow(ctx, `SELECT `+employeeColumns+` FROM employees
		WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL`, tenantID, userID))
}

func (r *Repository) Create(ctx context.Context, q database.Querier, employee domain.Employee) error {
	_, err := q.Exec(ctx, `
		INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id,
			manager_id, user_id, status, hired_on)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, COALESCE(NULLIF($10, ''), 'pending_activation')::employee_status, $11)
	`, employee.ID, employee.TenantID, employee.Number, employee.WorkEmail, employee.FullName,
		employee.DepartmentID, employee.PositionID, employee.ManagerID, employee.UserID, employee.Status, employee.HiredOn)
	return err
}

func (r *Repository) CreateEmploymentHistory(ctx context.Context, q database.Querier, employee domain.Employee) error {
	_, err := q.Exec(ctx, `
		INSERT INTO employment_histories (tenant_id, employee_id, department_id, position_id, manager_id, status, effective_from)
		VALUES ($1, $2, $3, $4, $5, COALESCE(NULLIF($6, ''), 'pending_activation')::employee_status, $7)
	`, employee.TenantID, employee.ID, employee.DepartmentID, employee.PositionID, employee.ManagerID, employee.Status, employee.HiredOn)
	return err
}

func (r *Repository) DepartmentExists(ctx context.Context, q database.Querier, tenantID, departmentID uuid.UUID) (bool, error) {
	return exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM departments WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL)`, tenantID, departmentID)
}

func (r *Repository) PositionExists(ctx context.Context, q database.Querier, tenantID, positionID uuid.UUID) (bool, error) {
	return exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM positions WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL)`, tenantID, positionID)
}

func (r *Repository) EmployeeExists(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error) {
	return exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM employees WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL)`, tenantID, employeeID)
}

func (r *Repository) DepartmentManagedBy(ctx context.Context, q database.Querier, tenantID, departmentID, managerID uuid.UUID) (bool, error) {
	var managed bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM departments
			WHERE tenant_id = $1 AND id = $2 AND manager_employee_id = $3 AND deleted_at IS NULL)
	`, tenantID, departmentID, managerID).Scan(&managed)
	return managed, err
}

func exists(ctx context.Context, q database.Querier, query string, tenantID, id uuid.UUID) (bool, error) {
	var result bool
	err := q.QueryRow(ctx, query, tenantID, id).Scan(&result)
	return result, err
}

func (r *Repository) InstanceForChange(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) (uuid.UUID, []byte, error) {
	var employeeID uuid.UUID
	var payload []byte
	err := q.QueryRow(ctx, `
		SELECT COALESCE(subject_employee_id, requester_employee_id), payload
		FROM workflow_instances
		WHERE tenant_id = $1 AND id = $2 AND request_type = 'employee_change'
	`, tenantID, instanceID).Scan(&employeeID, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, domain.ErrInstanceNotFound
	}
	return employeeID, payload, err
}

func (r *Repository) ApplyField(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, field, value string) error {
	var err error
	switch field {
	case "full_name":
		_, err = q.Exec(ctx, `UPDATE employees SET full_name = $1 WHERE tenant_id = $2 AND id = $3`, value, tenantID, employeeID)
	case "work_email":
		_, err = q.Exec(ctx, `UPDATE employees SET work_email = $1 WHERE tenant_id = $2 AND id = $3`, value, tenantID, employeeID)
	case "department_id":
		_, err = q.Exec(ctx, `UPDATE employees SET department_id = $1::uuid WHERE tenant_id = $2 AND id = $3`, value, tenantID, employeeID)
	case "position_id":
		_, err = q.Exec(ctx, `UPDATE employees SET position_id = $1::uuid WHERE tenant_id = $2 AND id = $3`, value, tenantID, employeeID)
	case "manager_id":
		_, err = q.Exec(ctx, `UPDATE employees SET manager_id = NULLIF($1,'')::uuid WHERE tenant_id = $2 AND id = $3`, value, tenantID, employeeID)
	default:
		return domain.ErrFieldNotAllowed
	}
	return err
}

func (r *Repository) CreateChange(ctx context.Context, q database.Querier, tenantID, employeeID, instanceID uuid.UUID, field string, before, after []byte) error {
	_, err := q.Exec(ctx, `
		INSERT INTO employee_changes (tenant_id, employee_id, instance_id, field, old_value, new_value, applied_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
	`, tenantID, employeeID, instanceID, field, before, after)
	return err
}

func (r *Repository) DefinitionIDByName(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `
		SELECT d.id FROM workflow_definitions d
		JOIN workflow_versions v ON v.tenant_id = d.tenant_id AND v.definition_id = d.id
		WHERE d.tenant_id = $1 AND lower(d.name) = lower($2) AND v.is_active LIMIT 1
	`, tenantID, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrWorkflowNotConfigured
	}
	return id, err
}

func (r *Repository) History(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) ([]domain.HistoryEntry, error) {
	rows, err := q.Query(ctx, `
		SELECT action, actor_user_id, occurred_at, before_value, after_value
		FROM audit_logs
		WHERE tenant_id = $1 AND entity_type = 'employee' AND entity_id = $2
		ORDER BY occurred_at, id
	`, tenantID, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []domain.HistoryEntry
	for rows.Next() {
		var entry domain.HistoryEntry
		if err := rows.Scan(&entry.Action, &entry.ActorUserID, &entry.OccurredAt, &entry.Before, &entry.After); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
