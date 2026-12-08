package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
)

func createUserWithSession(t *testing.T, f *permissionFixture, tenant uuid.UUID) (uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	userID := uuid.New()
	if _, err := f.pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userID, tenant, "target-"+userID.String()[:8]+"@acme.test", "hash"); err != nil {
		t.Fatal(err)
	}
	repo := identitypostgres.NewSessionRepository()
	users := identitypostgres.NewUserRepository()
	sessions := usecase.NewSessionService(repo, users, clock.Real{}, 30*time.Minute, 12*time.Hour)
	raw, _, err := sessions.Create(ctx, f.pool, tenant, userID, nil)
	if err != nil {
		t.Fatal(err)
	}
	return userID, raw
}

func patchUser(t *testing.T, f *permissionFixture, id uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/"+id.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: f.tokens[f.userA]})
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestDeactivationRevokesSessionsImmediately(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:update", "user:deactivate")
	target, raw := createUserWithSession(t, f, f.tenantA)
	rec := patchUser(t, f, target, `{"state":"inactive"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE user_id = $1`, target).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("sessions after deactivation = %d", count)
	}
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: raw})
	f.router.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("session after deactivation = %d", res.Code)
	}
}

func TestSelfRoleChangeIsRefused(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:update")
	rec := patchUser(t, f, f.userA, `{"role_ids":["`+f.roleA.String()+`"]}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "SELF_ROLE_CHANGE") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestRoleReplacementIsAtomic(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:update")
	target, _ := createUserWithSession(t, f, f.tenantA)
	unknown := uuid.New().String()
	rec := patchUser(t, f, target, `{"role_ids":["`+unknown+`"]}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "ROLE_NOT_FOUND") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM user_roles WHERE user_id = $1`, target).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("assignments changed after failed update = %d", count)
	}
}

func TestStateChangeIsTenantScoped(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:update", "user:deactivate")
	rec := patchUser(t, f, f.userB, `{"state":"inactive"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestAuditWrittenOnDeactivation(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "user:update", "user:deactivate")
	target, _ := createUserWithSession(t, f, f.tenantA)
	if rec := patchUser(t, f, target, `{"state":"suspended"}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE action = 'user.deactivated'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("audit rows = %d", count)
	}
}
