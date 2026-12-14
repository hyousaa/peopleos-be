package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyousaa/peopleos-be/internal/app"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

func TestDemoSeedIsIdempotent(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(cwd, "..", ".."))
	for i := 0; i < 2; i++ {
		cmd := exec.Command("go", "run", "./cmd/seed")
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "DATABASE_URL="+h.DBURL, "SEED_PASSWORD=fixture-password-123")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("seed run %d: %v\n%s", i+1, err, out)
		}
	}

	assertCount(t, ctx, h, `SELECT count(*) FROM tenants`, 2)
	assertCount(t, ctx, h, `SELECT count(*) FROM roles`, 10)
	assertCount(t, ctx, h, `SELECT count(*) FROM users`, 6)
	assertCount(t, ctx, h, `SELECT count(*) FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE name = 'System Administrator')`, 70)
	assertCount(t, ctx, h, `SELECT count(*) FROM departments`, 4)
	assertCount(t, ctx, h, `SELECT count(*) FROM positions`, 6)
	assertCount(t, ctx, h, `SELECT count(*) FROM employees`, 6)
	assertCount(t, ctx, h, `SELECT count(*) FROM workflow_definitions`, 6)
	assertCount(t, ctx, h, `SELECT count(*) FROM workflow_steps`, 10)
	assertCount(t, ctx, h, `SELECT count(*) FROM employees e WHERE e.work_email = 'employee@acme.test' AND e.manager_id IS NOT NULL`, 1)
	assertCount(t, ctx, h, `SELECT count(*) FROM employees e JOIN users u ON u.id = e.user_id AND u.tenant_id = e.tenant_id WHERE e.work_email = 'manager@acme.test'`, 1)
}

func TestSeededUsersCanLoginAndMeReturnsRole(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(cwd, "..", ".."))
	cmd := exec.Command("go", "run", "./cmd/seed")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "DATABASE_URL="+h.DBURL, "SEED_PASSWORD=fixture-password-123")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("seed: %v\n%s", err, out)
	}

	pool, err := database.Open(ctx, h.DBURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	cfg := config.Config{DatabaseURL: h.DBURL, SessionCookieName: "peopleos_session"}
	router := app.NewAPIRouter(app.NewDependencies(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), pool))

	for _, tc := range []struct {
		local string
		roles []string
	}{
		{"admin", []string{"System Administrator", "HR Administrator"}},
		{"manager", []string{"Department Manager"}},
		{"employee", []string{"Employee"}},
	} {
		rec := httptest.NewRecorder()
		body := fmt.Sprintf(`{"email":"%s@acme.test","password":"fixture-password-123"}`, tc.local)
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s login status = %d body = %s", tc.local, rec.Code, rec.Body.String())
		}
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatalf("%s login did not set a cookie", tc.local)
		}

		meRec := httptest.NewRecorder()
		meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		meReq.AddCookie(cookies[0])
		router.ServeHTTP(meRec, meReq)
		me := decodeMe(t, meRec)
		if len(me.Roles) != len(tc.roles) {
			t.Fatalf("%s roles = %+v, want %v", tc.local, me.Roles, tc.roles)
		}
		got := map[string]bool{}
		for _, role := range me.Roles {
			got[role.Name] = true
		}
		for _, want := range tc.roles {
			if !got[want] {
				t.Fatalf("%s roles = %+v, missing %s", tc.local, me.Roles, want)
			}
		}
	}
}

func assertCount(t *testing.T, ctx context.Context, h *Harness, query string, want int) {
	t.Helper()
	var got int
	if err := h.Pool.QueryRow(ctx, query).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s = %d, want %d", query, got, want)
	}
}
