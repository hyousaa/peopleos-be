package usecase

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type fakeSessionRepo struct {
	sessions map[uuid.UUID]domain.Session
	byHash   map[string]uuid.UUID
	user     domain.User
}

func newFakeSessionRepo() *fakeSessionRepo {
	return &fakeSessionRepo{sessions: map[uuid.UUID]domain.Session{}, byHash: map[string]uuid.UUID{}}
}

func (r *fakeSessionRepo) Create(_ context.Context, _ database.Querier, s domain.Session) error {
	r.sessions[s.ID] = s
	r.byHash[string(s.TokenHash)] = s.ID
	return nil
}

func (r *fakeSessionRepo) FindByTokenHash(_ context.Context, _ database.Querier, hash []byte) (domain.Session, error) {
	id, ok := r.byHash[string(hash)]
	if !ok {
		return domain.Session{}, domain.ErrSessionNotFound
	}
	return r.sessions[id], nil
}

func (r *fakeSessionRepo) Touch(_ context.Context, _ database.Querier, id uuid.UUID, at time.Time) error {
	s := r.sessions[id]
	s.LastSeenAt = at
	r.sessions[id] = s
	return nil
}

func (r *fakeSessionRepo) Delete(_ context.Context, _ database.Querier, id uuid.UUID) error {
	s, ok := r.sessions[id]
	if !ok {
		return domain.ErrSessionNotFound
	}
	delete(r.byHash, string(s.TokenHash))
	delete(r.sessions, id)
	return nil
}

func (r *fakeSessionRepo) DeleteAllForUser(_ context.Context, _ database.Querier, tenantID, userID uuid.UUID) error {
	for id, s := range r.sessions {
		if s.TenantID == tenantID && s.UserID == userID {
			delete(r.byHash, string(s.TokenHash))
			delete(r.sessions, id)
		}
	}
	return nil
}

func (r *fakeSessionRepo) Get(_ context.Context, _ database.Querier, tenantID, userID uuid.UUID) (domain.User, error) {
	if r.user.ID != userID || r.user.TenantID != tenantID {
		return domain.User{}, errors.New("user not found")
	}
	return r.user, nil
}

func TestSessionExpiresAtAbsolute12h(t *testing.T) {
	fake := &clock.Fake{NowValue: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, repo, fake, 30*time.Minute, 12*time.Hour)
	tenant, user := uuid.New(), uuid.New()
	repo.user = domain.User{ID: user, TenantID: tenant, Email: "a@test", State: "active"}

	raw, _, err := svc.Create(context.Background(), nil, tenant, user, net.ParseIP("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	fake.Advance(12 * time.Hour)
	if _, _, err := svc.Authenticate(context.Background(), nil, raw); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expired session: %v", err)
	}
}

func TestSessionExpiresAfter30mIdle(t *testing.T) {
	fake := &clock.Fake{NowValue: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, repo, fake, 30*time.Minute, 12*time.Hour)
	tenant, user := uuid.New(), uuid.New()
	repo.user = domain.User{ID: user, TenantID: tenant, Email: "a@test", State: "active"}

	raw, _, err := svc.Create(context.Background(), nil, tenant, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	fake.Advance(31 * time.Minute)
	if _, _, err := svc.Authenticate(context.Background(), nil, raw); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("idle session: %v", err)
	}
}

func TestTouchIsThrottledTo60s(t *testing.T) {
	fake := &clock.Fake{NowValue: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, repo, fake, 30*time.Minute, 12*time.Hour)
	tenant, user := uuid.New(), uuid.New()
	repo.user = domain.User{ID: user, TenantID: tenant, Email: "a@test", State: "active"}

	raw, created, err := svc.Create(context.Background(), nil, tenant, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	fake.Advance(30 * time.Second)
	if _, _, err := svc.Authenticate(context.Background(), nil, raw); err != nil {
		t.Fatal(err)
	}
	if got := repo.sessions[created.ID].LastSeenAt; !got.Equal(created.LastSeenAt) {
		t.Fatalf("touch happened before 60s: %v", got)
	}
	fake.Advance(31 * time.Second)
	if _, _, err := svc.Authenticate(context.Background(), nil, raw); err != nil {
		t.Fatal(err)
	}
	if got := repo.sessions[created.ID].LastSeenAt; !got.Equal(fake.Now()) {
		t.Fatalf("touch did not happen after 60s: %v", got)
	}
}
