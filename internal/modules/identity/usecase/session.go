package usecase

import (
	"context"
	"net"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/port"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

const touchInterval = 60 * time.Second

type SessionService struct {
	repo     port.SessionRepository
	users    port.UserReader
	clock    clock.Clock
	idle     time.Duration
	absolute time.Duration
}

func NewSessionService(repo port.SessionRepository, reader port.UserReader, clk clock.Clock, idle, absolute time.Duration) *SessionService {
	return &SessionService{repo: repo, users: reader, clock: clk, idle: idle, absolute: absolute}
}

func (s *SessionService) Create(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, ip net.IP) (string, domain.Session, error) {
	raw, hash, err := domain.NewSessionToken()
	if err != nil {
		return "", domain.Session{}, err
	}
	now := s.clock.Now()
	session := domain.Session{
		ID:         ids.New(),
		TenantID:   tenantID,
		UserID:     userID,
		TokenHash:  hash,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(s.absolute),
		IP:         ip,
	}
	if err := s.repo.Create(ctx, q, session); err != nil {
		return "", domain.Session{}, err
	}
	return raw, session, nil
}

func (s *SessionService) Authenticate(ctx context.Context, q database.Querier, raw string) (domain.Session, domain.User, error) {
	session, err := s.repo.FindByTokenHash(ctx, q, domain.HashToken(raw))
	if err != nil {
		return domain.Session{}, domain.User{}, err
	}
	now := s.clock.Now()
	if !now.Before(session.ExpiresAt) || !now.Before(session.LastSeenAt.Add(s.idle)) {
		_ = s.repo.Delete(ctx, q, session.ID)
		return domain.Session{}, domain.User{}, domain.ErrSessionNotFound
	}
	if now.Sub(session.LastSeenAt) >= touchInterval {
		if err := s.repo.Touch(ctx, q, session.ID, now); err != nil {
			return domain.Session{}, domain.User{}, err
		}
		session.LastSeenAt = now
	}
	user, err := s.users.Get(ctx, q, session.TenantID, session.UserID)
	if err != nil {
		return domain.Session{}, domain.User{}, err
	}
	return session, user, nil
}

func (s *SessionService) Revoke(ctx context.Context, q database.Querier, raw string) error {
	session, err := s.repo.FindByTokenHash(ctx, q, domain.HashToken(raw))
	if err != nil {
		return err
	}
	return s.repo.Delete(ctx, q, session.ID)
}

func (s *SessionService) RevokeAllForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) error {
	return s.repo.DeleteAllForUser(ctx, q, tenantID, userID)
}
