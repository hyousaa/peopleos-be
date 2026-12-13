package usecase

import (
	"context"
	"net"
	"time"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/port"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type LoginService struct {
	users       port.UserRepository
	sessions    *SessionService
	hasher      port.Hasher
	auditor     auditport.Writer
	clock       clock.Clock
	maxFailures int
	lockout     time.Duration
}

func NewLoginService(users port.UserRepository, sessions *SessionService, hasher port.Hasher, auditor auditport.Writer, clk clock.Clock, maxFailures int, lockout time.Duration) *LoginService {
	return &LoginService{
		users:       users,
		sessions:    sessions,
		hasher:      hasher,
		auditor:     auditor,
		clock:       clk,
		maxFailures: maxFailures,
		lockout:     lockout,
	}
}

func (s *LoginService) Login(ctx context.Context, q database.Querier, email, password, tenantSlug string, ip net.IP, requestID string) (string, domain.User, error) {
	var matches []domain.User
	var err error
	if tenantSlug != "" {
		matches, err = s.users.FindByEmailInTenant(ctx, q, email, tenantSlug)
	} else {
		matches, err = s.users.FindByEmail(ctx, q, email)
	}
	if err != nil {
		return "", domain.User{}, err
	}
	if len(matches) == 0 {
		return "", domain.User{}, domain.ErrInvalidCredentials
	}
	if len(matches) > 1 {
		return "", domain.User{}, domain.ErrTenantRequired
	}
	user := matches[0]
	now := s.clock.Now()

	if user.LockedUntil != nil && now.Before(*user.LockedUntil) {
		if err := s.audit(ctx, q, user, "auth.account_locked", requestID, ip); err != nil {
			return "", domain.User{}, err
		}
		return "", domain.User{}, domain.ErrInvalidCredentials
	}
	if user.State != "active" {
		if err := s.audit(ctx, q, user, "auth.login_failed", requestID, ip); err != nil {
			return "", domain.User{}, err
		}
		return "", domain.User{}, domain.ErrInvalidCredentials
	}

	ok, err := s.hasher.Verify(user.PasswordHash, password)
	if err != nil {
		return "", domain.User{}, err
	}
	if !ok {
		failures := user.FailedLogins + 1
		var lockedUntil *time.Time
		action := "auth.login_failed"
		if failures >= s.maxFailures {
			until := now.Add(s.lockout)
			lockedUntil = &until
			action = "auth.account_locked"
		}
		if err := s.users.UpdateLoginState(ctx, q, user.TenantID, user.ID, failures, lockedUntil); err != nil {
			return "", domain.User{}, err
		}
		if err := s.audit(ctx, q, user, action, requestID, ip); err != nil {
			return "", domain.User{}, err
		}
		return "", domain.User{}, domain.ErrInvalidCredentials
	}

	if user.FailedLogins != 0 || user.LockedUntil != nil {
		if err := s.users.UpdateLoginState(ctx, q, user.TenantID, user.ID, 0, nil); err != nil {
			return "", domain.User{}, err
		}
	}
	raw, _, err := s.sessions.Create(ctx, q, user.TenantID, user.ID, ip)
	if err != nil {
		return "", domain.User{}, err
	}
	if err := s.audit(ctx, q, user, "auth.login", requestID, ip); err != nil {
		return "", domain.User{}, err
	}
	return raw, user, nil
}

func (s *LoginService) audit(ctx context.Context, q database.Querier, user domain.User, action, requestID string, ip net.IP) error {
	actor := user.ID
	entity := user.ID
	return s.auditor.Write(ctx, q, auditdomain.Event{
		TenantID:    user.TenantID,
		ActorUserID: &actor,
		Action:      action,
		EntityType:  "user",
		EntityID:    &entity,
		RequestID:   requestID,
		IP:          ip,
	})
}
