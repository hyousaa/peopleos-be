package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func userRequest(t *testing.T, f *permissionFixture, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: f.tokens[f.userA]})
	f.router.ServeHTTP(rec, req)
	return rec
}

func createEmployee(t *testing.T, f *permissionFixture) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	dept, pos := uuid.New(), uuid.New()
	if _, err := f.pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, f.tenantA, "User Dept "+dept.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, pos, f.tenantA, "User Pos "+pos.String()); err != nil {
		t.Fatal(err)
	}
	employee := uuid.New()
	if _, err := f.pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, employee, f.tenantA, "USR-"+employee.String()[:8], "usr-"+employee.String()[:8]+"@example.test", "User Employee", dept, pos); err != nil {
		t.Fatal(err)
	}
	return employee
}

func TestCreateUserLinksEmployeeAndTenant(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:create")
	employee := createEmployee(t, f)
	body := `{"employee_id":"` + employee.String() + `","email":"new-user@acme.test","password":"long-enough-passphrase","role_ids":["` + f.roleA.String() + `"]}`
	rec := userRequest(t, f, http.MethodPost, "/api/v1/users", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var tenantID uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `SELECT tenant_id FROM users WHERE email = 'new-user@acme.test'`).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	if tenantID != f.tenantA {
		t.Fatalf("tenant = %s want %s", tenantID, f.tenantA)
	}
}

func TestSecondActiveAccountForEmployeeIs409(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:create")
	employee := createEmployee(t, f)
	body := `{"employee_id":"` + employee.String() + `","email":"first@acme.test","password":"long-enough-passphrase","role_ids":[]}`
	if rec := userRequest(t, f, http.MethodPost, "/api/v1/users", body); rec.Code != http.StatusCreated {
		t.Fatalf("first = %d body = %s", rec.Code, rec.Body.String())
	}
	body = `{"employee_id":"` + employee.String() + `","email":"second@acme.test","password":"long-enough-passphrase","role_ids":[]}`
	rec := userRequest(t, f, http.MethodPost, "/api/v1/users", body)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ACCOUNT_EXISTS") {
		t.Fatalf("second = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestDuplicateUserEmailIs409(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:create")
	firstEmployee, secondEmployee := createEmployee(t, f), createEmployee(t, f)
	body := `{"employee_id":"` + firstEmployee.String() + `","email":"dup@acme.test","password":"long-enough-passphrase","role_ids":[]}`
	if rec := userRequest(t, f, http.MethodPost, "/api/v1/users", body); rec.Code != http.StatusCreated {
		t.Fatalf("first = %d body = %s", rec.Code, rec.Body.String())
	}
	body = `{"employee_id":"` + secondEmployee.String() + `","email":"DUP@acme.test","password":"long-enough-passphrase","role_ids":[]}`
	rec := userRequest(t, f, http.MethodPost, "/api/v1/users", body)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "EMAIL_EXISTS") {
		t.Fatalf("second = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestCreateUserRejectsCrossTenantRole(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:create")
	employee := createEmployee(t, f)
	body := `{"employee_id":"` + employee.String() + `","email":"cross@acme.test","password":"long-enough-passphrase","role_ids":["` + f.roleB.String() + `"]}`
	rec := userRequest(t, f, http.MethodPost, "/api/v1/users", body)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "ROLE_NOT_FOUND") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestUserListIsTenantScopedAndPaginated(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:read")
	rec := userRequest(t, f, http.MethodGet, "/api/v1/users?page=1&per_page=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"total":1`) || strings.Contains(rec.Body.String(), "perm-b@globex.test") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestUserListIncludesRoles(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:read")
	rec := userRequest(t, f, http.MethodGet, "/api/v1/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data []struct {
			Email string `json:"email"`
			Roles []struct {
				ID uuid.UUID `json:"id"`
			} `json:"roles"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, user := range body.Data {
		if user.Email != "perm-a@acme.test" {
			continue
		}
		if len(user.Roles) != 1 || user.Roles[0].ID != f.roleA {
			t.Fatalf("roles = %+v, want %s", user.Roles, f.roleA)
		}
		return
	}
	t.Fatalf("user missing from list: %s", rec.Body.String())
}

func TestPerPageAbove100IsRejected(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:read")
	rec := userRequest(t, f, http.MethodGet, "/api/v1/users?page=1&per_page=101", "")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "INVALID_PAGINATION") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}
