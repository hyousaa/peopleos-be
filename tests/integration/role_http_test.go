package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func grantRolePermissions(t *testing.T, f *permissionFixture, userID uuid.UUID, keys ...string) {
	t.Helper()
	ctx := context.Background()
	for _, key := range keys {
		parts := strings.SplitN(key, ":", 2)
		if _, err := f.pool.Exec(ctx, `
			INSERT INTO role_permissions (tenant_id, role_id, permission_id)
			SELECT ur.tenant_id, ur.role_id, p.id FROM user_roles ur
			JOIN permissions p ON p.resource = $2 AND p.action = $3
			WHERE ur.user_id = $1
			ON CONFLICT DO NOTHING
		`, userID, parts[0], parts[1]); err != nil {
			t.Fatal(err)
		}
	}
}

func roleRequest(t *testing.T, f *permissionFixture, method, path, body string, userID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: f.tokens[userID]})
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestCreateRoleStoresUnderSessionTenant(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:create")
	rec := roleRequest(t, f, http.MethodPost, "/api/v1/roles", `{"name":"Reviewer","scope":"department"}`, f.userA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var tenantID uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `SELECT tenant_id FROM roles WHERE name = 'Reviewer'`).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	if tenantID != f.tenantA {
		t.Fatalf("tenant = %s want %s", tenantID, f.tenantA)
	}
}

func TestDuplicateRoleNameIs409(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:create")
	body := `{"name":"Duplicate","scope":"tenant"}`
	if rec := roleRequest(t, f, http.MethodPost, "/api/v1/roles", body, f.userA); rec.Code != http.StatusCreated {
		t.Fatalf("first create = %d", rec.Code)
	}
	if rec := roleRequest(t, f, http.MethodPost, "/api/v1/roles", body, f.userA); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ROLE_EXISTS") {
		t.Fatalf("duplicate = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestDeleteAssignedRoleIsRefused(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	rec := roleRequest(t, f, http.MethodDelete, "/api/v1/roles/"+f.roleA.String(), "", f.userA)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ROLE_IN_USE") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestSystemRoleCannotBeDeleted(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	id := uuid.New()
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO roles (id, tenant_id, name, scope, is_system) VALUES ($1, $2, $3, 'tenant', true)`, id, f.tenantA, "System Role "+id.String()); err != nil {
		t.Fatal(err)
	}
	rec := roleRequest(t, f, http.MethodDelete, "/api/v1/roles/"+id.String(), "", f.userA)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ROLE_SYSTEM") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestRoleManagementWithoutPermissionIs403(t *testing.T) {
	f := newPermissionFixture(t)
	rec := roleRequest(t, f, http.MethodPost, "/api/v1/roles", `{"name":"No Perm","scope":"tenant"}`, f.userA)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestRoleAuditWritten(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:create")
	if rec := roleRequest(t, f, http.MethodPost, "/api/v1/roles", `{"name":"Audited","scope":"tenant"}`, f.userA); rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE action = 'role.created'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("role.created audit rows = %d", count)
	}
}

func TestRoleRenameAndDelete(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	id := uuid.New()
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO roles (id, tenant_id, name, scope, is_system) VALUES ($1, $2, 'Rename Me', 'department', false)`, id, f.tenantA); err != nil {
		t.Fatal(err)
	}
	rec := roleRequest(t, f, http.MethodPatch, "/api/v1/roles/"+id.String(), `{"name":"Renamed"}`, f.userA)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec := roleRequest(t, f, http.MethodDelete, "/api/v1/roles/"+id.String(), "", f.userA); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d body = %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE action IN ('role.updated','role.deleted')`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("role audit rows = %d", count)
	}
}

func TestSystemRoleCannotBeUpdatedOrRewritten(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	id := uuid.New()
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO roles (id, tenant_id, name, scope, is_system) VALUES ($1, $2, $3, 'tenant', true)`, id, f.tenantA, "System Update "+id.String()); err != nil {
		t.Fatal(err)
	}
	if rec := roleRequest(t, f, http.MethodPatch, "/api/v1/roles/"+id.String(), `{"is_active":false}`, f.userA); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ROLE_SYSTEM") {
		t.Fatalf("patch system = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec := roleRequest(t, f, http.MethodPut, "/api/v1/roles/"+id.String()+"/permissions", `{"permissions":["role:read"]}`, f.userA); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ROLE_SYSTEM") {
		t.Fatalf("permissions system = %d body = %s", rec.Code, rec.Body.String())
	}
}
