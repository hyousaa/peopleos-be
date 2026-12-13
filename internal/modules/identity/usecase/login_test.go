package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	identitydomain "github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type fakeUserRepo struct {
	users        []identitydomain.User
	tenantSlugs  map[uuid.UUID]string
	failures     int
	locked       *time.Time
	failureCalls int
}

func (r *fakeUserRepo) FindByEmail(_ context.Context, _ database.Querier, email string) ([]identitydomain.User, error) {
	var found []identitydomain.User
	for _, u := range r.users {
		if strings.EqualFold(u.Email, email) {
			found = append(found, u)
		}
	}
	return found, nil
}

func (r *fakeUserRepo) FindByEmailInTenant(_ context.Context, _ database.Querier, email, tenantSlug string) ([]identitydomain.User, error) {
	var found []identitydomain.User
	for _, u := range r.users {
		if strings.EqualFold(u.Email, email) && strings.EqualFold(r.tenantSlugs[u.TenantID], tenantSlug) {
			found = append(found, u)
		}
	}
	return found, nil
}

func (r *fakeUserRepo) Get(_ context.Context, _ database.Querier, tenantID, userID uuid.UUID) (identitydomain.User, error) {
	for _, u := range r.users {
		if u.TenantID == tenantID && u.ID == userID {
			return u, nil
		}
	}
	return identitydomain.User{}, errors.New("not found")
}

func (r *fakeUserRepo) Create(context.Context, database.Querier, identitydomain.User) error {
	return nil
}
func (r *fakeUserRepo) UpdatePassword(context.Context, database.Querier, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (r *fakeUserRepo) SetState(context.Context, database.Querier, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (r *fakeUserRepo) List(context.Context, database.Querier, uuid.UUID, int, int) ([]identitydomain.User, int, error) {
	return nil, 0, nil
}
func (r *fakeUserRepo) CountLinkedEmployees(context.Context, database.Querier, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (r *fakeUserRepo) ReplaceRoles(context.Context, database.Querier, uuid.UUID, uuid.UUID, []uuid.UUID) error {
	return nil
}
func (r *fakeUserRepo) UpdateLoginState(_ context.Context, _ database.Querier, _ uuid.UUID, userID uuid.UUID, failures int, locked *time.Time) error {
	r.failureCalls++
	r.failures = failures
	r.locked = locked
	for i := range r.users {
		if r.users[i].ID == userID {
			r.users[i].FailedLogins = failures
			r.users[i].LockedUntil = locked
		}
	}
	return nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(string) (string, error) { return "encoded", nil }
func (fakeHasher) Verify(_, plain string) (bool, error) {
	return plain == "correct horse battery staple", nil
}

type fakeAuditor struct {
	events []auditdomain.Event
	fail   error
}

func (a *fakeAuditor) Write(_ context.Context, _ database.Querier, e auditdomain.Event) error {
	if a.fail != nil {
		return a.fail
	}
	a.events = append(a.events, e)
	return nil
}

func newLoginFixture() (*LoginService, *fakeUserRepo, *fakeAuditor, *clock.Fake) {
	fake := &clock.Fake{NowValue: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	users := &fakeUserRepo{}
	sessions := newFakeSessionRepo()
	auditor := &fakeAuditor{}
	svc := NewLoginService(users, NewSessionService(sessions, sessions, fake, 30*time.Minute, 12*time.Hour), fakeHasher{}, auditor, fake, 5, 15*time.Minute)
	return svc, users, auditor, fake
}

func TestLoginFailsWhenAuditWriteFails(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	tenant, userID := uuid.New(), uuid.New()
	users.users = []identitydomain.User{{ID: userID, TenantID: tenant, Email: "a@test", PasswordHash: "encoded", State: "active"}}
	auditor.fail = errors.New("audit unavailable")

	raw, _, err := svc.Login(context.Background(), nil, "a@test", "correct horse battery staple", "", nil, "req-1")
	if err == nil || raw != "" {
		t.Fatalf("login must fail when audit fails: raw=%q err=%v", raw, err)
	}
}

func TestLoginSuccessWritesAuditAndSession(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	tenant, userID := uuid.New(), uuid.New()
	users.users = []identitydomain.User{{ID: userID, TenantID: tenant, Email: "a@test", PasswordHash: "encoded", State: "active"}}

	raw, user, err := svc.Login(context.Background(), nil, "A@TEST", "correct horse battery staple", "", nil, "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if raw == "" || user.ID != userID {
		t.Fatalf("raw = %q user = %+v", raw, user)
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != "auth.login" {
		t.Fatalf("events = %+v", auditor.events)
	}
}

func TestWrongPasswordIsGenericAndIncrements(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	tenant, userID := uuid.New(), uuid.New()
	users.users = []identitydomain.User{{ID: userID, TenantID: tenant, Email: "a@test", PasswordHash: "encoded", State: "active"}}

	_, _, err := svc.Login(context.Background(), nil, "a@test", "wrong", "", nil, "req-1")
	if !errors.Is(err, identitydomain.ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if users.failures != 1 || users.failureCalls != 1 {
		t.Fatalf("failures = %d calls = %d", users.failures, users.failureCalls)
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != "auth.login_failed" {
		t.Fatalf("events = %+v", auditor.events)
	}
}

func TestFifthFailureLocksFor15m(t *testing.T) {
	svc, users, auditor, fake := newLoginFixture()
	tenant, userID := uuid.New(), uuid.New()
	users.users = []identitydomain.User{{ID: userID, TenantID: tenant, Email: "a@test", PasswordHash: "encoded", State: "active"}}

	for i := 0; i < 5; i++ {
		if _, _, err := svc.Login(context.Background(), nil, "a@test", "wrong", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if users.failures != 5 || users.locked == nil || !users.locked.Equal(fake.Now().Add(15*time.Minute)) {
		t.Fatalf("failures = %d locked = %v", users.failures, users.locked)
	}
	if auditor.events[len(auditor.events)-1].Action != "auth.account_locked" {
		t.Fatalf("last event = %+v", auditor.events[len(auditor.events)-1])
	}
}

func TestInactiveAndSuspendedAreDeniedAndAudited(t *testing.T) {
	for _, state := range []string{"inactive", "suspended"} {
		svc, users, auditor, _ := newLoginFixture()
		tenant, userID := uuid.New(), uuid.New()
		users.users = []identitydomain.User{{ID: userID, TenantID: tenant, Email: "a@test", PasswordHash: "encoded", State: state}}

		if _, _, err := svc.Login(context.Background(), nil, "a@test", "correct horse battery staple", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
			t.Fatalf("%s: %v", state, err)
		}
		if len(auditor.events) != 1 || auditor.events[0].Action != "auth.login_failed" {
			t.Fatalf("%s events = %+v", state, auditor.events)
		}
	}
}

func TestUnknownEmailWritesNoAudit(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	users.users = nil
	if _, _, err := svc.Login(context.Background(), nil, "nobody@test", "wrong", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if len(auditor.events) != 0 || users.failureCalls != 0 {
		t.Fatalf("events = %+v calls = %d", auditor.events, users.failureCalls)
	}
}

func TestDuplicateEmailAcrossTenantsRequiresTenant(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	users.users = []identitydomain.User{
		{ID: uuid.New(), TenantID: uuid.New(), Email: "a@test", PasswordHash: "encoded", State: "active"},
		{ID: uuid.New(), TenantID: uuid.New(), Email: "a@test", PasswordHash: "encoded", State: "active"},
	}
	if _, _, err := svc.Login(context.Background(), nil, "a@test", "correct horse battery staple", "", nil, "req-1"); !errors.Is(err, identitydomain.ErrTenantRequired) {
		t.Fatalf("err = %v", err)
	}
	if len(auditor.events) != 0 {
		t.Fatalf("ambiguous login must not audit: %+v", auditor.events)
	}
}

func TestTenantSlugResolvesAmbiguousEmail(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	tenantA, tenantB := uuid.New(), uuid.New()
	userA := identitydomain.User{ID: uuid.New(), TenantID: tenantA, Email: "a@test", PasswordHash: "encoded", State: "active"}
	userB := identitydomain.User{ID: uuid.New(), TenantID: tenantB, Email: "a@test", PasswordHash: "encoded", State: "active"}
	users.users = []identitydomain.User{userA, userB}
	users.tenantSlugs = map[uuid.UUID]string{tenantA: "acme", tenantB: "globex"}

	raw, user, err := svc.Login(context.Background(), nil, "a@test", "correct horse battery staple", "globex", nil, "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if raw == "" || user.ID != userB.ID {
		t.Fatalf("raw = %q user = %+v", raw, user)
	}
	if len(auditor.events) != 1 || auditor.events[0].TenantID != tenantB {
		t.Fatalf("events = %+v", auditor.events)
	}
}

func TestUnknownTenantSlugIsInvalidCredentials(t *testing.T) {
	svc, users, auditor, _ := newLoginFixture()
	tenant := uuid.New()
	users.users = []identitydomain.User{{ID: uuid.New(), TenantID: tenant, Email: "a@test", PasswordHash: "encoded", State: "active"}}
	users.tenantSlugs = map[uuid.UUID]string{tenant: "acme"}

	if _, _, err := svc.Login(context.Background(), nil, "a@test", "correct horse battery staple", "other", nil, "req-1"); !errors.Is(err, identitydomain.ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if len(auditor.events) != 0 {
		t.Fatalf("unknown tenant must not audit: %+v", auditor.events)
	}
}
