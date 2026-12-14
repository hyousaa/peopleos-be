package integration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	leavedomain "github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
)

func TestAuthRateLimit(t *testing.T) {
	cfg := config.Config{
		DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session",
		AuthRatePerMin: 2, WriteRatePerMin: 60, RateBurst: 2, MaxBodyBytes: 1 << 20,
		ExposeResetToken: true,
	}
	f := newAuthFixture(t, cfg)
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
			strings.NewReader(`{"email":"http@example.test","password":"wrong"}`)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d", i+1, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"http@example.test","password":"wrong"}`)))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("limited status = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
}

func TestBodyLimit(t *testing.T) {
	cfg := config.Config{
		DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session",
		AuthRatePerMin: 100, WriteRatePerMin: 100, RateBurst: 100, MaxBodyBytes: 10,
	}
	f := newAuthFixture(t, cfg)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"http@example.test","password":"correct horse battery staple"}`)))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestMetricsEndpointExposesCounts(t *testing.T) {
	cfg := config.Config{
		DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session",
		AuthRatePerMin: 100, WriteRatePerMin: 100, RateBurst: 100, MaxBodyBytes: 1 << 20,
	}
	f := newAuthFixture(t, cfg)
	f.login(t)

	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `peopleos_http_requests_total{method="POST"`) {
		t.Fatalf("metrics missing request counter:\n%s", body)
	}
	if strings.Contains(body, f.tenant.String()) {
		t.Fatal("metrics leaked a tenant identifier")
	}
}

func TestLeaveTypeAdministration(t *testing.T) {
	f := newLeaveFixture(t)
	ctx := context.Background()

	created, err := f.leaves.CreateType(ctx, f.tenant, f.requester, "Study", 5, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := f.leaves.ListTypes(ctx, f.h.Pool, f.tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(types) != 3 {
		t.Fatalf("types = %+v", types)
	}

	if _, err := f.leaves.CreateType(ctx, f.tenant, f.requester, "study", 5, "req", nil); !errors.Is(err, leavedomain.ErrTypeExists) {
		t.Fatalf("duplicate type: %v", err)
	}

	balances, err := f.leaves.Balances(ctx, f.h.Pool, f.tenant, f.requester)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, balance := range balances {
		if balance.LeaveTypeID == created.ID && balance.Remaining == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("new type missing from balances: %+v", balances)
	}

	if err := f.leaves.DeleteType(ctx, f.tenant, f.requester, created.ID, "req", nil); err != nil {
		t.Fatal(err)
	}
	f.submit(t, f.annual, "2026-06-01", "2026-06-01")
	if err := f.leaves.DeleteType(ctx, f.tenant, f.requester, f.annual, "req", nil); !errors.Is(err, leavedomain.ErrTypeInUse) {
		t.Fatalf("delete referenced type: %v", err)
	}
}
