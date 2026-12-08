package isolation

import (
	"context"
	"io"
	"log/slog"
	"net/http"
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
	Router  http.Handler
	TenantA uuid.UUID
	TenantB uuid.UUID
	UserA   uuid.UUID
	UserB   uuid.UUID
	Tokens  map[uuid.UUID]string
}

func New(t *testing.T) *Harness {
	t.Helper()
	base := integration.New(t)
	ctx := context.Background()
	h := &Harness{
		Harness: base,
		TenantA: uuid.New(),
		TenantB: uuid.New(),
		UserA:   uuid.New(),
		UserB:   uuid.New(),
		Tokens:  map[uuid.UUID]string{},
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
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h.Router = app.NewAPIRouter(app.NewDependencies(cfg, logger, h.Pool))
	return h
}
