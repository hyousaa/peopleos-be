package isolation

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/app"
	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/tests/integration"
)

type Harness struct {
	*integration.Harness
	Router    http.Handler
	TenantA   uuid.UUID
	TenantB   uuid.UUID
	UserA     uuid.UUID
	UserB     uuid.UUID
	RoleA     uuid.UUID
	RoleB     uuid.UUID
	EmployeeA uuid.UUID
	EmployeeB uuid.UUID
	Tokens    map[uuid.UUID]string
	LogOutput *bytes.Buffer
}

func testDBURL() string {
	if v := os.Getenv("TEST_ISOLATION_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://peopleos:peopleos_dev@localhost:5432/peopleos_iso_test?sslmode=disable"
}

func New(t *testing.T) *Harness {
	t.Helper()
	base := integration.NewWithDBURL(t, testDBURL())
	ctx := context.Background()
	h := &Harness{
		Harness:   base,
		TenantA:   uuid.New(),
		TenantB:   uuid.New(),
		UserA:     uuid.New(),
		UserB:     uuid.New(),
		RoleA:     uuid.New(),
		RoleB:     uuid.New(),
		EmployeeA: uuid.New(),
		EmployeeB: uuid.New(),
		Tokens:    map[uuid.UUID]string{},
		LogOutput: &bytes.Buffer{},
	}
	for _, tenant := range []uuid.UUID{h.TenantA, h.TenantB} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "tenant "+tenant.String()); err != nil {
			t.Fatal(err)
		}
	}
	users := []struct {
		id, tenant uuid.UUID
		email      string
	}{{h.UserA, h.TenantA, "iso-a@acme.test"}, {h.UserB, h.TenantB, "iso-b@globex.test"}}
	for _, user := range users {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, user.id, user.tenant, user.email, "hash"); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct {
		tenant, user, role, employee uuid.UUID
		email                        string
	}{{h.TenantA, h.UserA, h.RoleA, h.EmployeeA, "emp-a@acme.test"}, {h.TenantB, h.UserB, h.RoleB, h.EmployeeB, "emp-b@globex.test"}} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, scope) VALUES ($1, $2, $3, 'tenant')`, item.role, item.tenant, "Admin "+item.tenant.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, item.tenant, item.user, item.role); err != nil {
			t.Fatal(err)
		}
		for _, key := range []struct{ resource, action string }{{"role", "update"}, {"user", "update"}, {"user", "deactivate"}} {
			if _, err := h.Pool.Exec(ctx, `
				INSERT INTO role_permissions (tenant_id, role_id, permission_id)
				SELECT $1, $2, p.id FROM permissions p WHERE p.resource = $3 AND p.action = $4
			`, item.tenant, item.role, key.resource, key.action); err != nil {
				t.Fatal(err)
			}
		}
		dept, pos := uuid.New(), uuid.New()
		if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, item.tenant, "Dept "+dept.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, pos, item.tenant, "Pos "+pos.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, user_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'active', CURRENT_DATE)`, item.employee, item.tenant, "ISO-"+item.employee.String()[:8], item.email, "Iso User", dept, pos, item.user); err != nil {
			t.Fatal(err)
		}
	}

	repo := identitypostgres.NewSessionRepository()
	userRepo := identitypostgres.NewUserRepository()
	sessions := usecase.NewSessionService(repo, userRepo, clock.Real{}, 30*time.Minute, 12*time.Hour)
	for _, user := range users {
		raw, _, err := sessions.Create(ctx, h.Pool, user.tenant, user.id, nil)
		if err != nil {
			t.Fatal(err)
		}
		h.Tokens[user.id] = raw
	}
	cfg := config.Config{DatabaseURL: h.DBURL, SessionCookieName: "peopleos_session"}
	logger := slog.New(slog.NewJSONHandler(h.LogOutput, nil))
	h.Router = app.NewAPIRouter(app.NewDependencies(cfg, logger, h.Pool))
	return h
}

func (h *Harness) Request(t *testing.T, method, path, body string, actor uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: h.Tokens[actor]})
	h.Router.ServeHTTP(rec, req)
	return rec
}
