package usecase

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/notification/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/notification/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

type Service struct {
	repo      port.Repository
	telemetry telemetry.Emitter
}

func NewService(repo port.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) SetTelemetry(emitter telemetry.Emitter) {
	s.telemetry = emitter
}

func (s *Service) Notify(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, kind string, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := s.repo.Create(ctx, q, domain.Notification{
		ID: ids.New(), TenantID: tenantID, UserID: userID, Kind: kind, Payload: body,
	}); err != nil {
		return err
	}
	if s.telemetry != nil {
		s.telemetry.Emit(ctx, "notification_delivered", map[string]any{"notification_type": kind})
	}
	return nil
}

func (s *Service) NotifyPermission(ctx context.Context, q database.Querier, tenantID uuid.UUID, permission, kind string, payload map[string]any, exclude *uuid.UUID) error {
	subscribers, err := s.repo.Subscribers(ctx, q, tenantID, permission)
	if err != nil {
		return err
	}
	for _, userID := range subscribers {
		if exclude != nil && userID == *exclude {
			continue
		}
		if err := s.Notify(ctx, q, tenantID, userID, kind, payload); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, page, perPage int) ([]domain.Notification, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	return s.repo.List(ctx, q, tenantID, userID, page, perPage)
}

func (s *Service) MarkRead(ctx context.Context, q database.Querier, tenantID, userID, id uuid.UUID) error {
	rows, err := s.repo.MarkRead(ctx, q, tenantID, userID, id)
	if err != nil {
		return err
	}
	if rows == 1 {
		return nil
	}
	owner, err := s.repo.Owner(ctx, q, tenantID, id)
	if err != nil {
		return err
	}
	if owner != userID {
		return domain.ErrForbidden
	}
	return nil
}
