package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/app"
	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	identitypassword "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/password"
	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	identitydomain "github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/password"
)

func TestHTTPLoginLocksAndAuditsFailures(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session", LoginMaxFailures: 3, LoginLockout: time.Minute}
	f := newAuthFixture(t, cfg)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		body := strings.NewReader(`{"email":"http@example.test","password":"wrong"}`)
		f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", body))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d body = %s", i+1, rec.Code, rec.Body.String())
		}
	}
	var failures int
	if err := f.pool.QueryRow(ctx, `SELECT failed_logins FROM users WHERE id = $1`, f.userID).Scan(&failures); err != nil {
		t.Fatal(err)
	}
	if failures != 3 {
		t.Fatalf("failed_logins = %d, want 3", failures)
	}
	var locked bool
	if err := f.pool.QueryRow(ctx, `SELECT locked_until IS NOT NULL FROM users WHERE id = $1`, f.userID).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if !locked {
		t.Fatal("account was not locked after three failures")
	}
	var events int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action IN ('auth.login_failed', 'auth.account_locked')`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 3 {
		t.Fatalf("failure audit rows = %d, want 3", events)
	}

	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"email":"http@example.test","password":"correct horse battery staple"}`)
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", body))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("locked login status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestHTTPLoginRequiresTenantForAmbiguousEmail(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	hash, err := password.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []struct {
		slug string
		id   uuid.UUID
	}{{"acme", uuid.New()}, {"globex", uuid.New()}} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name, slug) VALUES ($1, $2, $3)`, tenant.id, tenant.slug, tenant.slug); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`,
			uuid.New(), tenant.id, "shared@example.test", hash); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Config{DatabaseURL: h.DBURL, SessionCookieName: "peopleos_session"}
	router := app.NewAPIRouter(app.NewDependencies(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), h.Pool))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"shared@example.test","password":"correct horse battery staple"}`)))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "TENANT_REQUIRED") {
		t.Fatalf("ambiguous login status = %d body = %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"shared@example.test","password":"correct horse battery staple","tenant":"globex"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("tenant login status = %d body = %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("tenant login did not set a cookie")
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"shared@example.test","password":"correct horse battery staple","tenant":"nobody"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown tenant status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestLoginWritesAuditAndLocksAfterFailures(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenant, userID := uuid.New(), uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "login tenant"); err != nil {
		t.Fatal(err)
	}
	hash, err := password.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userID, tenant, "login@example.test", hash); err != nil {
		t.Fatal(err)
	}

	users := identitypostgres.NewUserRepository()
	sessions := identitypostgres.NewSessionRepository()
	auditor := auditpostgres.NewWriter(clock.Real{})
	svc := usecase.NewLoginService(users, usecase.NewSessionService(sessions, sessions, clock.Real{}, 30*time.Minute, 12*time.Hour), identitypassword.NewArgon2id(), auditor, clock.Real{}, 5, 15*time.Minute)

	if _, _, err := svc.Login(ctx, h.Pool, "login@example.test", "wrong", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	var failed int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'auth.login_failed'`).Scan(&failed); err != nil {
		t.Fatal(err)
	}
	if failed != 1 {
		t.Fatalf("failed audit rows = %d", failed)
	}
	var attempts int
	if err := h.Pool.QueryRow(ctx, `SELECT failed_logins FROM users WHERE id = $1`, userID).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 {
		t.Fatalf("failed_logins = %d", attempts)
	}

	for i := 0; i < 4; i++ {
		if _, _, err := svc.Login(ctx, h.Pool, "login@example.test", "wrong", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var locked int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1 AND locked_until IS NOT NULL`, userID).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if locked != 1 {
		t.Fatal("fifth failure must lock the account")
	}

	raw, _, err := svc.Login(ctx, h.Pool, "login@example.test", "correct horse battery staple", "", nil, "req-1")
	if !errors.Is(err, identitydomain.ErrInvalidCredentials) || raw != "" {
		t.Fatalf("locked account must stay locked: raw=%q err=%v", raw, err)
	}

	if _, _, err := svc.Login(ctx, h.Pool, "unknown@example.test", "wrong", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
		t.Fatalf("unknown email: %v", err)
	}
	var total int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 6 {
		t.Fatalf("audit rows = %d, want 6 (five failures, one locked)", total)
	}
}
