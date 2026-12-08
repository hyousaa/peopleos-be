package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
)

func TestSessionRepositoryAndService(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenant, userID := uuid.New(), uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "session tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userID, tenant, "session@example.test", "hash"); err != nil {
		t.Fatal(err)
	}

	repo := postgres.NewSessionRepository()
	svc := usecase.NewSessionService(repo, repo, clock.Real{}, 30*time.Minute, 12*time.Hour)
	raw, session, err := svc.Create(ctx, h.Pool, tenant, userID, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, user, err := svc.Authenticate(ctx, h.Pool, raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != session.ID || user.ID != userID || user.TenantID != tenant {
		t.Fatalf("session = %+v user = %+v", got, user)
	}
	if err := svc.Revoke(ctx, h.Pool, raw); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Authenticate(ctx, h.Pool, raw); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("revoked session: %v", err)
	}
}
