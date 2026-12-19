package postgres

import (
	"context"

	"github.com/google/uuid"

	identitydomain "github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	identityport "github.com/hyousaa/peopleos-be/internal/modules/identity/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

var _ identityport.RoleReader = (*RoleReader)(nil)

type RoleReader struct {
	db database.Querier
}

func NewRoleReader(db database.Querier) *RoleReader {
	return &RoleReader{db: db}
}

func (r *RoleReader) RolesForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]identitydomain.RoleSummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT r.id, r.name, r.scope::text, r.is_active
		FROM user_roles ur JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		WHERE ur.tenant_id = $1 AND ur.user_id = $2 AND r.is_active
		ORDER BY r.name
	`, tenantID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []identitydomain.RoleSummary
	for rows.Next() {
		var role identitydomain.RoleSummary
		if err := rows.Scan(&role.ID, &role.Name, &role.Scope, &role.IsActive); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (r *RoleReader) RolesForUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID][]identitydomain.RoleSummary, error) {
	result := make(map[uuid.UUID][]identitydomain.RoleSummary, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT ur.user_id, r.id, r.name, r.scope::text, r.is_active
		FROM user_roles ur JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		WHERE ur.tenant_id = $1 AND ur.user_id = ANY($2) AND r.is_active
		ORDER BY ur.user_id, r.name
	`, tenantID, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID uuid.UUID
		var role identitydomain.RoleSummary
		if err := rows.Scan(&userID, &role.ID, &role.Name, &role.Scope, &role.IsActive); err != nil {
			return nil, err
		}
		result[userID] = append(result[userID], role)
	}
	return result, rows.Err()
}

func (r *RoleReader) AssignRoles(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, roleIDs []uuid.UUID) error {
	for _, roleID := range roleIDs {
		if _, err := q.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenantID, userID, roleID); err != nil {
			return err
		}
	}
	return nil
}

func (r *RoleReader) PermissionsForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT p.resource || ':' || p.action
		FROM user_roles ur
		JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.tenant_id = $1 AND ur.user_id = $2 AND r.is_active
		ORDER BY 1
	`, tenantID, userID)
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

func (r *RoleReader) RolesByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]identitydomain.RoleSummary, error) {
	if len(ids) == 0 {
		return []identitydomain.RoleSummary{}, nil
	}
	rows, err := r.db.Query(ctx, `SELECT id, name, scope::text, is_active FROM roles WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []identitydomain.RoleSummary
	for rows.Next() {
		var role identitydomain.RoleSummary
		if err := rows.Scan(&role.ID, &role.Name, &role.Scope, &role.IsActive); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}
