package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
)

var _ authport.ScopeReader = (*ScopeReader)(nil)

type ScopeReader struct {
	pool *pgxpool.Pool
}

func NewScopeReader(pool *pgxpool.Pool) *ScopeReader {
	return &ScopeReader{pool: pool}
}

func (r *ScopeReader) ScopesFor(ctx context.Context, tenantID, userID uuid.UUID, permission string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT r.scope::text
		FROM user_roles ur
		JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.tenant_id = $1 AND ur.user_id = $2 AND r.is_active
		  AND p.resource || ':' || p.action = $3
		ORDER BY 1
	`, tenantID, userID, permission)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var scopes []string
	for rows.Next() {
		var scope string
		if err := rows.Scan(&scope); err != nil {
			return nil, err
		}
		scopes = append(scopes, scope)
	}
	return scopes, rows.Err()
}
