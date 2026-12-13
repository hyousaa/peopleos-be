package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

const departmentColumns = `id, tenant_id, name, parent_id, manager_employee_id`

func scanDepartment(row pgx.Row) (domain.Department, error) {
	var department domain.Department
	err := row.Scan(&department.ID, &department.TenantID, &department.Name, &department.ParentID, &department.ManagerEmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Department{}, domain.ErrDepartmentNotFound
	}
	return department, err
}

func (r *Repository) ListDepartments(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Department, error) {
	rows, err := q.Query(ctx, `SELECT `+departmentColumns+` FROM departments
		WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY lower(name)`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var departments []domain.Department
	for rows.Next() {
		department, err := scanDepartment(rows)
		if err != nil {
			return nil, err
		}
		departments = append(departments, department)
	}
	return departments, rows.Err()
}

func (r *Repository) GetDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Department, error) {
	return scanDepartment(q.QueryRow(ctx, `SELECT `+departmentColumns+` FROM departments
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id))
}

func (r *Repository) CreateDepartment(ctx context.Context, q database.Querier, department domain.Department) error {
	_, err := q.Exec(ctx, `
		INSERT INTO departments (id, tenant_id, name, parent_id, manager_employee_id)
		VALUES ($1, $2, $3, $4, $5)
	`, department.ID, department.TenantID, department.Name, department.ParentID, department.ManagerEmployeeID)
	return err
}

func (r *Repository) RenameDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, name string) error {
	_, err := q.Exec(ctx, `UPDATE departments SET name = $1 WHERE tenant_id = $2 AND id = $3 AND deleted_at IS NULL`, name, tenantID, id)
	return err
}

func (r *Repository) SetDepartmentParent(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, parentID *uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE departments SET parent_id = $1 WHERE tenant_id = $2 AND id = $3 AND deleted_at IS NULL`, parentID, tenantID, id)
	return err
}

func (r *Repository) SetDepartmentManager(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, managerID *uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE departments SET manager_employee_id = $1 WHERE tenant_id = $2 AND id = $3 AND deleted_at IS NULL`, managerID, tenantID, id)
	return err
}

func (r *Repository) SoftDeleteDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE departments SET deleted_at = now() WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id)
	return err
}

func (r *Repository) CountActiveEmployeesInDepartment(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM employees
		WHERE tenant_id = $1 AND department_id = $2 AND deleted_at IS NULL
		  AND status IN ('pending_activation', 'active')
	`, tenantID, id).Scan(&count)
	return count, err
}

func (r *Repository) CountChildDepartments(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM departments
		WHERE tenant_id = $1 AND parent_id = $2 AND deleted_at IS NULL
	`, tenantID, id).Scan(&count)
	return count, err
}

const positionColumns = `id, tenant_id, title`

func scanPosition(row pgx.Row) (domain.Position, error) {
	var position domain.Position
	err := row.Scan(&position.ID, &position.TenantID, &position.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Position{}, domain.ErrPositionNotFound
	}
	return position, err
}

func (r *Repository) ListPositions(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Position, error) {
	rows, err := q.Query(ctx, `SELECT `+positionColumns+` FROM positions
		WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY lower(title)`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var positions []domain.Position
	for rows.Next() {
		position, err := scanPosition(rows)
		if err != nil {
			return nil, err
		}
		positions = append(positions, position)
	}
	return positions, rows.Err()
}

func (r *Repository) GetPosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Position, error) {
	return scanPosition(q.QueryRow(ctx, `SELECT `+positionColumns+` FROM positions
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id))
}

func (r *Repository) CreatePosition(ctx context.Context, q database.Querier, position domain.Position) error {
	_, err := q.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`,
		position.ID, position.TenantID, position.Title)
	return err
}

func (r *Repository) RenamePosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, title string) error {
	_, err := q.Exec(ctx, `UPDATE positions SET title = $1 WHERE tenant_id = $2 AND id = $3 AND deleted_at IS NULL`, title, tenantID, id)
	return err
}

func (r *Repository) SoftDeletePosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE positions SET deleted_at = now() WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id)
	return err
}

func (r *Repository) EmployeeExists(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM employees WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL)
	`, tenantID, employeeID).Scan(&exists)
	return exists, err
}

func (r *Repository) CountEmployeesInPosition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM employees
		WHERE tenant_id = $1 AND position_id = $2 AND deleted_at IS NULL
	`, tenantID, id).Scan(&count)
	return count, err
}
