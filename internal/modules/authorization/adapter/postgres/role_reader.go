package postgres

import (
	"context"

	"github.com/google/uuid"

	identitydomain "github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type RoleReader struct {
	db database.Querier
}

func NewRoleReader(db database.Querier) *RoleReader {
	return &RoleReader{db: db}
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
