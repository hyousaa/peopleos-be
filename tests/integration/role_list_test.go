package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	authusecase "github.com/hyousaa/peopleos-be/internal/modules/authorization/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

func TestRoleListIncludesPermissionsAndCounts(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "roles tenant")
	role := uuid.New()
	mustExec(t, h, `INSERT INTO roles (id, tenant_id, name, scope, is_active, is_system) VALUES ($1, $2, 'HR Partner', 'tenant', true, false)`, role, tenant)
	mustExec(t, h, `INSERT INTO role_permissions (tenant_id, role_id, permission_id)
		SELECT $1, $2, p.id FROM permissions p WHERE p.resource || ':' || p.action IN ('employee:read', 'request:read')`, tenant, role)
	user := newUser(t, h, tenant, "own")
	mustExec(t, h, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenant, user, role)

	svc := authusecase.NewRoleService(authpostgres.NewRoleRepository(), auditpostgres.NewWriter(clock.Real{}), database.NewTransactor(h.Pool))
	roles, err := svc.List(ctx, h.Pool, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, access := range roles {
		if access.Role.ID == role {
			found = true
			if len(access.Permissions) != 2 || access.UserCount != 1 {
				t.Fatalf("access = %+v", access)
			}
		}
	}
	if !found {
		t.Fatalf("role missing from %+v", roles)
	}

	other := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, other, "other")
	otherRoles, err := svc.List(ctx, h.Pool, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(otherRoles) != 0 {
		t.Fatalf("cross-tenant roles = %+v", otherRoles)
	}
}
