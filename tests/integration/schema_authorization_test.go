package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestAuthorizationSchemaConstraints(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenantA := uuid.New()
	tenantB := uuid.New()
	for _, id := range []uuid.UUID{tenantA, tenantB} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, "tenant "+id.String()); err != nil {
			t.Fatal(err)
		}
	}

	var count int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM permissions`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 34 {
		t.Fatalf("permission count = %d", count)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO permissions (resource, action) VALUES ('user', 'read')`); err == nil {
		t.Fatal("duplicate permission must fail")
	}

	userA := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userA, tenantA, "rbac@example.test", "hash"); err != nil {
		t.Fatal(err)
	}
	roleID := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, scope) VALUES ($1, $2, $3, 'tenant')`, roleID, tenantA, "Manager"); err != nil {
		t.Fatal(err)
	}
	var active bool
	if err := h.Pool.QueryRow(ctx, `SELECT is_active FROM roles WHERE id = $1`, roleID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Fatal("roles.is_active must default to true")
	}

	if _, err := h.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenantB, userA, roleID); err == nil {
		t.Fatal("user_roles must reject another tenant's user")
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO role_permissions (tenant_id, role_id, permission_id) SELECT $1, $2, id FROM permissions WHERE resource = 'user' AND action = 'read'`, tenantB, roleID); err == nil {
		t.Fatal("role_permissions must reject another tenant's role")
	}

	var scope string
	if err := h.Pool.QueryRow(ctx, `SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = 'permission_scope' ORDER BY enumsortorder LIMIT 1`).Scan(&scope); err != nil {
		t.Fatal(err)
	}
	if scope != "tenant" {
		t.Fatalf("first permission_scope = %q", scope)
	}
}
