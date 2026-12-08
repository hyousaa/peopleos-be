package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/app"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type permissionFixture struct {
	router  *gin.Engine
	pool    database.Querier
	tenantA uuid.UUID
	tenantB uuid.UUID
	userA   uuid.UUID
	userB   uuid.UUID
	roleA   uuid.UUID
	roleB   uuid.UUID
	tokens  map[uuid.UUID]string
}

func newPermissionFixture(t *testing.T) *permissionFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	f := &permissionFixture{tenantA: uuid.New(), tenantB: uuid.New(), userA: uuid.New(), userB: uuid.New(), roleA: uuid.New(), roleB: uuid.New(), tokens: map[uuid.UUID]string{}}
	for _, tenant := range []uuid.UUID{f.tenantA, f.tenantB} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "tenant "+tenant.String()); err != nil {
			t.Fatal(err)
		}
	}
	users := []struct {
		id, tenant uuid.UUID
		email      string
	}{{f.userA, f.tenantA, "perm-a@acme.test"}, {f.userB, f.tenantB, "perm-b@globex.test"}}
	for _, user := range users {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, user.id, user.tenant, user.email, "hash"); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []struct {
		id, tenant uuid.UUID
	}{{f.roleA, f.tenantA}, {f.roleB, f.tenantB}} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, scope) VALUES ($1, $2, $3, 'tenant')`, role.id, role.tenant, "Reader "+role.id.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, role.tenant, map[uuid.UUID]uuid.UUID{f.tenantA: f.userA, f.tenantB: f.userB}[role.tenant], role.id); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `
			INSERT INTO role_permissions (tenant_id, role_id, permission_id)
			SELECT $1, $2, p.id FROM permissions p WHERE p.resource = 'employee' AND p.action = 'read'
		`, role.tenant, role.id); err != nil {
			t.Fatal(err)
		}
	}

	sessionRepo := identitypostgres.NewSessionRepository()
	userRepo := identitypostgres.NewUserRepository()
	sessions := usecase.NewSessionService(sessionRepo, userRepo, clock.Real{}, 30*time.Minute, 12*time.Hour)
	for _, user := range users {
		raw, _, err := sessions.Create(ctx, h.Pool, user.tenant, user.id, nil)
		if err != nil {
			t.Fatal(err)
		}
		f.tokens[user.id] = raw
	}

	deps := app.NewDependencies(config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session"}, slog.New(slog.NewTextHandler(io.Discard, nil)), h.Pool)
	checker := authpostgres.NewPermissionChecker(h.Pool)
	f.router = app.NewAPIRouter(deps)
	f.router.GET("/probe", app.RequireSession(deps.Authenticator), app.RequirePermission(checker, "employee:read"), func(c *gin.Context) {
		principal, _ := requestctx.Get(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"ok": true, "tenant_id": principal.TenantID})
	})
	f.pool = h.Pool
	return f
}

func (f *permissionFixture) probe(t *testing.T, userID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: f.tokens[userID]})
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestEndpointWithoutPermissionIs403(t *testing.T) {
	f := newPermissionFixture(t)
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM role_permissions WHERE role_id = $1`, f.roleA); err != nil {
		t.Fatal(err)
	}
	rec := f.probe(t, f.userA)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "FORBIDDEN") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestPermissionFromAnyRoleGrants(t *testing.T) {
	f := newPermissionFixture(t)
	if rec := f.probe(t, f.userA); rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestInactiveRoleGrantsNothing(t *testing.T) {
	f := newPermissionFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `UPDATE roles SET is_active = false WHERE id = $1`, f.roleA); err != nil {
		t.Fatal(err)
	}
	if rec := f.probe(t, f.userA); rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestPermissionCheckIsTenantScoped(t *testing.T) {
	f := newPermissionFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, f.roleA); err != nil {
		t.Fatal(err)
	}
	if rec := f.probe(t, f.userA); rec.Code != http.StatusForbidden {
		t.Fatalf("tenant A status = %d", rec.Code)
	}
	if rec := f.probe(t, f.userB); rec.Code != http.StatusOK {
		t.Fatalf("tenant B status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestNoPermissionLeaksInResponse(t *testing.T) {
	f := newPermissionFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, f.roleA); err != nil {
		t.Fatal(err)
	}
	rec := f.probe(t, f.userA)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "employee:read") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}
