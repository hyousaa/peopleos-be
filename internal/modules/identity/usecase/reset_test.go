package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type fakeResetRepo struct {
	items map[uuid.UUID]domain.PasswordReset
}

func newFakeResetRepo() *fakeResetRepo {
	return &fakeResetRepo{items: map[uuid.UUID]domain.PasswordReset{}}
}

func (r *fakeResetRepo) Create(_ context.Context, _ database.Querier, reset domain.PasswordReset) error {
	r.items[reset.ID] = reset
	return nil
}

func (r *fakeResetRepo) FindByTokenHash(_ context.Context, _ database.Querier, hash []byte) (domain.PasswordReset, error) {
	for _, item := range r.items {
		if string(item.TokenHash) == string(hash) {
			return item, nil
		}
	}
	return domain.PasswordReset{}, domain.ErrInvalidResetToken
}

func (r *fakeResetRepo) MarkUsed(_ context.Context, _ database.Querier, id uuid.UUID, at time.Time) error {
	item := r.items[id]
	item.UsedAt = &at
	r.items[id] = item
	return nil
}

func (r *fakeResetRepo) DeleteUnusedForUser(_ context.Context, _ database.Querier, tenantID, userID uuid.UUID) error {
	for id, item := range r.items {
		if item.TenantID == tenantID && item.UserID == userID && item.UsedAt == nil {
			delete(r.items, id)
		}
	}
	return nil
}

func newResetFixture() (*ResetService, *fakeUserRepo, *fakeResetRepo, *fakeAuditor, *clock.Fake) {
	fake := &clock.Fake{NowValue: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	users := &fakeUserRepo{}
	resets := newFakeResetRepo()
	auditor := &fakeAuditor{}
	sessions := newFakeSessionRepo()
	svc := NewResetService(users, resets, fakeHasher{}, NewSessionService(sessions, sessions, fake, 30*time.Minute, 12*time.Hour), auditor, fake, 30*time.Minute)
	return svc, users, resets, auditor, fake
}

func TestResetUnknownEmailIsGeneric202(t *testing.T) {
	svc, users, _, auditor, _ := newResetFixture()
	users.users = nil
	token, issued, err := svc.Issue(context.Background(), nil, "nobody@test", "req-1", nil)
	if err != nil || issued || token != "" || len(auditor.events) != 0 {
		t.Fatalf("token=%q issued=%v err=%v events=%+v", token, issued, err, auditor.events)
	}
}

func TestResetTokenValid30m(t *testing.T) {
	svc, users, _, _, fake := newResetFixture()
	tenant, userID := uuid.New(), uuid.New()
	users.users = []domain.User{{ID: userID, TenantID: tenant, Email: "a@test", State: "active"}}
	token, issued, err := svc.Issue(context.Background(), nil, "a@test", "req-1", nil)
	if err != nil || !issued {
		t.Fatalf("issued=%v err=%v", issued, err)
	}
	fake.Advance(31 * time.Minute)
	if err := svc.Confirm(context.Background(), nil, token, "long-enough-passphrase", "req-2"); !errors.Is(err, domain.ErrInvalidResetToken) {
		t.Fatalf("expired token: %v", err)
	}
}

func TestConfirmRejectsWeakPassword(t *testing.T) {
	svc, _, _, _, _ := newResetFixture()
	if err := svc.Confirm(context.Background(), nil, "token", "short", "req-2"); !errors.Is(err, domain.ErrWeakPassword) {
		t.Fatalf("err = %v", err)
	}
}

func TestIssueAuditsRequest(t *testing.T) {
	svc, users, _, auditor, _ := newResetFixture()
	tenant, userID := uuid.New(), uuid.New()
	users.users = []domain.User{{ID: userID, TenantID: tenant, Email: "a@test", State: "active"}}
	if _, _, err := svc.Issue(context.Background(), nil, "a@test", "req-1", nil); err != nil {
		t.Fatal(err)
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != "auth.password_reset_requested" {
		t.Fatalf("events = %+v", auditor.events)
	}
}
