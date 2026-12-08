package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PermissionChecker struct {
	pool *pgxpool.Pool
}

func NewPermissionChecker(pool *pgxpool.Pool) *PermissionChecker {
	return &PermissionChecker{pool: pool}
}

func (c *PermissionChecker) PermissionsForUser(ctx context.Context, tenantID, userID uuid.UUID) (map[string]struct{}, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT p.resource || ':' || p.action
		FROM user_roles ur
		JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.tenant_id = $1 AND ur.user_id = $2 AND r.is_active
	`, tenantID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	permissions := map[string]struct{}{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		permissions[key] = struct{}{}
	}
	return permissions, rows.Err()
}
