package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestIdentitySchemaConstraints(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenantA := uuid.New()
	tenantB := uuid.New()
	for _, id := range []uuid.UUID{tenantA, tenantB} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, "tenant "+id.String()); err != nil {
			t.Fatal(err)
		}
	}

	userA := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userA, tenantA, "Admin@Example.test", "hash"); err != nil {
		t.Fatal(err)
	}

	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, uuid.New(), tenantA, "admin@example.test", "hash"); err == nil {
		t.Fatal("duplicate lower-case email in one tenant must fail")
	}

	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, uuid.New(), tenantB, "ADMIN@example.test", "hash"); err != nil {
		t.Fatalf("same email in another tenant must succeed: %v", err)
	}

	if _, err := h.Pool.Exec(ctx, `INSERT INTO sessions (id, tenant_id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4, now() + interval '12 hours')`, uuid.New(), tenantB, userA, []byte("token")); err == nil {
		t.Fatal("session for another tenant's user must fail")
	}

	resetID := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO password_resets (id, tenant_id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4, now() + interval '30 minutes')`, resetID, tenantA, userA, []byte("reset")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userA); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM password_resets WHERE id = $1`, resetID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("password reset did not cascade: %d rows", remaining)
	}

	var state string
	if err := h.Pool.QueryRow(ctx, `SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = 'account_state' ORDER BY enumsortorder LIMIT 1`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "active" {
		t.Fatalf("first account_state = %q", state)
	}
}
