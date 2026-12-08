package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	identitypassword "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/password"
	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	identitydomain "github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/password"
)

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

	if _, _, err := svc.Login(ctx, h.Pool, "login@example.test", "wrong", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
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
		if _, _, err := svc.Login(ctx, h.Pool, "login@example.test", "wrong", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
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

	raw, _, err := svc.Login(ctx, h.Pool, "login@example.test", "correct horse battery staple", nil, "req-1")
	if !errors.Is(err, identitydomain.ErrInvalidCredentials) || raw != "" {
		t.Fatalf("locked account must stay locked: raw=%q err=%v", raw, err)
	}

	if _, _, err := svc.Login(ctx, h.Pool, "unknown@example.test", "wrong", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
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
