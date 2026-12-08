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
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

type ResetService struct {
	users    port.UserRepository
	resets   port.ResetRepository
	hasher   port.Hasher
	sessions *SessionService
	auditor  auditport.Writer
	clock    clock.Clock
	ttl      time.Duration
}

func NewResetService(users port.UserRepository, resets port.ResetRepository, hasher port.Hasher, sessions *SessionService, auditor auditport.Writer, clk clock.Clock, ttl time.Duration) *ResetService {
	return &ResetService{users: users, resets: resets, hasher: hasher, sessions: sessions, auditor: auditor, clock: clk, ttl: ttl}
}

func (s *ResetService) Issue(ctx context.Context, q database.Querier, email, requestID string, ip net.IP) (string, bool, error) {
	matches, err := s.users.FindByEmail(ctx, q, email)
	if err != nil {
		return "", false, err
	}
	if len(matches) != 1 {
		return "", false, nil
	}
	user := matches[0]
	if err := s.resets.DeleteUnusedForUser(ctx, q, user.TenantID, user.ID); err != nil {
		return "", false, err
	}
	raw, hash, err := domain.NewSessionToken()
	if err != nil {
		return "", false, err
	}
	now := s.clock.Now()
	reset := domain.PasswordReset{
		ID:        ids.New(),
		TenantID:  user.TenantID,
		UserID:    user.ID,
		TokenHash: hash,
		ExpiresAt: now.Add(s.ttl),
	}
	if err := s.resets.Create(ctx, q, reset); err != nil {
		return "", false, err
	}
	if err := s.writeAudit(ctx, q, user, "auth.password_reset_requested", requestID, ip); err != nil {
		return "", false, err
	}
	return raw, true, nil
}

func (s *ResetService) Confirm(ctx context.Context, q database.Querier, rawToken, newPassword, requestID string) error {
	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}
	reset, err := s.resets.FindByTokenHash(ctx, q, domain.HashToken(rawToken))
	if err != nil {
		return err
	}
	now := s.clock.Now()
	if reset.UsedAt != nil || !now.Before(reset.ExpiresAt) {
		return domain.ErrInvalidResetToken
	}
	user, err := s.users.Get(ctx, q, reset.TenantID, reset.UserID)
	if err != nil {
		return err
	}
	hash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	if err := s.resets.MarkUsed(ctx, q, reset.ID, now); err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, q, user.TenantID, user.ID, hash); err != nil {
		return err
	}
	if err := s.sessions.RevokeAllForUser(ctx, q, user.TenantID, user.ID); err != nil {
		return err
	}
	return s.writeAudit(ctx, q, user, "auth.password_reset_completed", requestID, nil)
}

func (s *ResetService) writeAudit(ctx context.Context, q database.Querier, user domain.User, action, requestID string, ip net.IP) error {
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
