package integration

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/app"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/password"
)

type isolationFixture struct {
	router   http.Handler
	pool     database.Querier
	tenants  map[string]uuid.UUID
	users    map[string]uuid.UUID
	employee map[string]uuid.UUID
}

func newIsolationFixture(t *testing.T) *isolationFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	f := &isolationFixture{
		pool: h.Pool, tenants: map[string]uuid.UUID{}, users: map[string]uuid.UUID{}, employee: map[string]uuid.UUID{},
	}
	hash, err := password.Hash("isolation-pass")
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"acme", "globex"} {
		tenant, user, dept, position, employee, role := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
		f.tenants[slug], f.users[slug], f.employee[slug] = tenant, user, employee
		mustExec(t, h, `INSERT INTO tenants (id, name, slug) VALUES ($1, $2, $3)`, tenant, "Tenant "+slug, slug)
		mustExec(t, h, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, 'same@example.test', $3)`, user, tenant, hash)
		mustExec(t, h, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering "+slug)
		mustExec(t, h, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer "+slug)
		mustExec(t, h, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', '2026-01-05')`,
			employee, tenant, "E-"+slug, slug+"@"+slug+".test", "Person "+slug, dept, position)
		mustExec(t, h, `INSERT INTO roles (id, tenant_id, name, scope) VALUES ($1, $2, $3, 'tenant')`, role, tenant, "Reader "+slug)
		mustExec(t, h, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenant, user, role)
		mustExec(t, h, `INSERT INTO role_permissions (tenant_id, role_id, permission_id)
			SELECT $1, $2, p.id FROM permissions p WHERE (p.resource = 'employee' AND p.action = 'read') OR (p.resource = 'audit' AND p.action = 'read')`,
			tenant, role)
		mustExec(t, h, `INSERT INTO audit_logs (id, tenant_id, action, entity_type) VALUES ($1, $2, $3, 'employee')`,
			uuid.New(), tenant, "employee.viewed."+slug)
	}
	deps := app.NewDependencies(config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session"},
		slog.New(slog.NewTextHandler(io.Discard, nil)), h.Pool)
	f.router = app.NewAPIRouter(deps)
	return f
}

func (f *isolationFixture) login(t *testing.T, slug string) *http.Cookie {
	t.Helper()
	body := `{"email":"same@example.test","password":"isolation-pass"}`
	if slug != "" {
		body = `{"email":"same@example.test","password":"isolation-pass","tenant":"` + slug + `"}`
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login (%q) = %d body = %s", slug, rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login did not set a cookie")
	}
	return cookies[0]
}

func (f *isolationFixture) get(t *testing.T, cookie *http.Cookie, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestLoginRequiresUniqueTenantWithAmbiguousEmail(t *testing.T) {
	f := newIsolationFixture(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"same@example.test","password":"isolation-pass"}`))
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "TENANT_REQUIRED") {
		t.Fatalf("ambiguous login = %d body = %s", rec.Code, rec.Body.String())
	}

	bad := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"same@example.test","password":"isolation-pass","tenant":"nope"}`))
	f.router.ServeHTTP(bad, badReq)
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("wrong slug = %d body = %s", bad.Code, bad.Body.String())
	}

	f.login(t, "acme")
	f.login(t, "globex")
}

func TestCrossTenantReadsAreNotFound(t *testing.T) {
	f := newIsolationFixture(t)
	cookieA := f.login(t, "acme")
	cookieB := f.login(t, "globex")

	rec := f.get(t, cookieA, "/api/v1/employees/"+f.employee["globex"].String())
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant employee = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec := f.get(t, cookieB, "/api/v1/employees/"+f.employee["globex"].String()); rec.Code != http.StatusOK {
		t.Fatalf("own employee = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestForgedTenantQueryIsIgnored(t *testing.T) {
	f := newIsolationFixture(t)
	cookieA := f.login(t, "acme")
	rec := f.get(t, cookieA, "/api/v1/employees?per_page=100&tenant_id="+f.tenants["globex"].String())
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, employee := range payload.Data {
		if employee.ID == f.employee["globex"].String() {
			t.Fatal("tenant B employee leaked into tenant A list")
		}
	}
}

func TestAuditListStaysInsideTenant(t *testing.T) {
	f := newIsolationFixture(t)
	cookieA := f.login(t, "acme")
	rec := f.get(t, cookieA, "/api/v1/audit-logs?per_page=100")
	if rec.Code != http.StatusOK {
		t.Fatalf("audit = %d body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "employee.viewed.globex") {
		t.Fatal("tenant B audit event leaked")
	}
	if !strings.Contains(rec.Body.String(), "employee.viewed.acme") {
		t.Fatal("tenant A audit event missing")
	}
}
