package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type RoleRepository struct{}

func NewRoleRepository() *RoleRepository {
	return &RoleRepository{}
}

func (r *RoleRepository) List(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Role, error) {
	rows, err := q.Query(ctx, `SELECT id, tenant_id, name, scope::text, is_active, is_system FROM roles WHERE tenant_id = $1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []domain.Role
	for rows.Next() {
		role, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (r *RoleRepository) Get(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Role, error) {
	return scanRole(q.QueryRow(ctx, `SELECT id, tenant_id, name, scope::text, is_active, is_system FROM roles WHERE tenant_id = $1 AND id = $2`, tenantID, id))
}

func (r *RoleRepository) Create(ctx context.Context, q database.Querier, role domain.Role) error {
	_, err := q.Exec(ctx, `
		INSERT INTO roles (id, tenant_id, name, scope, is_active, is_system)
		VALUES ($1, $2, $3, $4::permission_scope, $5, $6)
	`, role.ID, role.TenantID, role.Name, role.Scope, role.IsActive, role.IsSystem)
	return err
}

func (r *RoleRepository) Update(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, isActive bool) error {
	_, err := q.Exec(ctx, `UPDATE roles SET is_active = $1 WHERE tenant_id = $2 AND id = $3`, isActive, tenantID, id)
	return err
}

func (r *RoleRepository) Rename(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, name string) error {
	_, err := q.Exec(ctx, `UPDATE roles SET name = $1 WHERE tenant_id = $2 AND id = $3`, name, tenantID, id)
	return err
}

func (r *RoleRepository) Delete(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error {
	_, err := q.Exec(ctx, `DELETE FROM roles WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	return err
}

func (r *RoleRepository) ReplacePermissions(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, permissionIDs []uuid.UUID) error {
	if _, err := q.Exec(ctx, `DELETE FROM role_permissions WHERE tenant_id = $1 AND role_id = $2`, tenantID, id); err != nil {
		return err
	}
	for _, permissionID := range permissionIDs {
		if _, err := q.Exec(ctx, `INSERT INTO role_permissions (tenant_id, role_id, permission_id) VALUES ($1, $2, $3)`, tenantID, id, permissionID); err != nil {
			return err
		}
	}
	return nil
}

func (r *RoleRepository) PermissionsForRole(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT p.resource || ':' || p.action
		FROM role_permissions rp
		JOIN roles r ON r.id = rp.role_id AND r.tenant_id = rp.tenant_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE rp.tenant_id = $1 AND rp.role_id = $2 AND r.is_active
		ORDER BY 1
	`, tenantID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (r *RoleRepository) PermissionIDs(ctx context.Context, q database.Querier) (map[string]uuid.UUID, error) {
	rows, err := q.Query(ctx, `SELECT id, resource || ':' || action FROM permissions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		result[key] = id
	}
	return result, rows.Err()
}

func (r *RoleRepository) CountUserAssignments(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM user_roles WHERE tenant_id = $1 AND role_id = $2`, tenantID, id).Scan(&count)
	return count, err
}

func scanRole(row pgx.Row) (domain.Role, error) {
	var role domain.Role
	err := row.Scan(&role.ID, &role.TenantID, &role.Name, &role.Scope, &role.IsActive, &role.IsSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Role{}, domain.ErrRoleNotFound
	}
	return role, err
}
