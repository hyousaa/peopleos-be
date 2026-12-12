package integration

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hyousaa/peopleos-be/internal/app"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/password"
)

type authFixture struct {
	router    http.Handler
	pool      *pgxpool.Pool
	tenant    uuid.UUID
	userID    uuid.UUID
	logOutput *bytes.Buffer
}

func newAuthFixture(t *testing.T, cfg config.Config) *authFixture {
	t.Helper()
	ctx := context.Background()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := ResetDatabase(pool); err != nil {
		t.Fatal(err)
	}
	tenant, userID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "http tenant"); err != nil {
		t.Fatal(err)
	}
	hash, err := password.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userID, tenant, "http@example.test", hash); err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	deps := app.NewDependencies(cfg, logger, pool)
	return &authFixture{router: app.NewAPIRouter(deps), pool: pool, tenant: tenant, userID: userID, logOutput: logs}
}

func (f *authFixture) login(t *testing.T) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"email":"http@example.test","password":"correct horse battery staple"}`)
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body = %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login did not set a cookie")
	}
	return cookies[0]
}

func TestLoginSetsCookieAndMeReturnsPrincipal(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session", SessionAbsoluteTimeout: 45 * time.Minute}
	f := newAuthFixture(t, cfg)
	cookie := f.login(t)
	if cookie.Name != "peopleos_session" || !cookie.HttpOnly || cookie.MaxAge != int(45*time.Minute/time.Second) {
		t.Fatalf("cookie = %+v", cookie)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), f.tenant.String()) || !strings.Contains(rec.Body.String(), "http@example.test") {
		t.Fatalf("me body = %s", rec.Body.String())
	}
}

func TestMeWithoutSessionIs401(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session"}
	f := newAuthFixture(t, cfg)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "UNAUTHENTICATED") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestLogoutDeletesSessionAndClearsCookie(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session"}
	f := newAuthFixture(t, cfg)
	cookie := f.login(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout = %d", rec.Code)
	}
}

func TestForgedTenantInBodyAndQueryIsIgnoredAndLogged(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session"}
	f := newAuthFixture(t, cfg)
	cookie := f.login(t)
	other := uuid.New().String()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me?tenant_id="+other, strings.NewReader(`{"tenant_id":"`+other+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), other) {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(f.logOutput.String(), "client_tenant_ignored") {
		t.Fatalf("log = %s", f.logOutput.String())
	}
}

func TestInactiveSessionRejected(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session"}
	f := newAuthFixture(t, cfg)
	cookie := f.login(t)
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM sessions`); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}
