package usecase

import (
	"context"
	"net"
	"strings"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

func (s *Service) ListTypes(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.LeaveType, error) {
	return s.repo.ListTypes(ctx, q, tenantID)
}

func (s *Service) CreateType(ctx context.Context, tenantID, actorID uuid.UUID, name string, annualDays float64, requestID string, ip net.IP) (domain.LeaveType, error) {
	name = strings.TrimSpace(name)
	if name == "" || annualDays < 0 {
		return domain.LeaveType{}, domain.ErrInvalidType
	}
	leaveType := domain.LeaveType{ID: ids.New(), TenantID: tenantID, Name: name, AnnualDays: annualDays}
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		if err := s.repo.CreateType(ctx, q, leaveType); err != nil {
			if database.IsUniqueViolation(err) {
				return domain.ErrTypeExists
			}
			return err
		}
		return s.auditType(ctx, q, tenantID, actorID, "leave_type.created", leaveType.ID, nil,
			map[string]any{"name": name, "annual_days": annualDays}, requestID, ip)
	})
	return leaveType, err
}

func (s *Service) UpdateType(ctx context.Context, tenantID, actorID, id uuid.UUID, name *string, annualDays *float64, requestID string, ip net.IP) (domain.LeaveType, error) {
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if trimmed == "" {
			return domain.LeaveType{}, domain.ErrInvalidType
		}
		name = &trimmed
	}
	if annualDays != nil && *annualDays < 0 {
		return domain.LeaveType{}, domain.ErrInvalidType
	}
	var updated domain.LeaveType
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		current, err := s.repo.TypeByID(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if err := s.repo.UpdateType(ctx, q, tenantID, id, name, annualDays); err != nil {
			if database.IsUniqueViolation(err) {
				return domain.ErrTypeExists
			}
			return err
		}
		updated = current
		if name != nil {
			updated.Name = *name
		}
		if annualDays != nil {
			updated.AnnualDays = *annualDays
		}
		return s.auditType(ctx, q, tenantID, actorID, "leave_type.updated", id,
			map[string]any{"name": current.Name, "annual_days": current.AnnualDays},
			map[string]any{"name": updated.Name, "annual_days": updated.AnnualDays}, requestID, ip)
	})
	return updated, err
}

func (s *Service) DeleteType(ctx context.Context, tenantID, actorID, id uuid.UUID, requestID string, ip net.IP) error {
	return s.tx.WithinTx(ctx, func(q database.Querier) error {
		if _, err := s.repo.TypeByID(ctx, q, tenantID, id); err != nil {
			return err
		}
		balances, err := s.repo.CountBalancesForType(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if balances > 0 {
			return domain.ErrTypeInUse
		}
		if err := s.repo.SoftDeleteType(ctx, q, tenantID, id); err != nil {
			return err
		}
		return s.auditType(ctx, q, tenantID, actorID, "leave_type.deleted", id, nil, nil, requestID, ip)
	})
}

func (s *Service) auditType(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, action string, id uuid.UUID, before, after any, requestID string, ip net.IP) error {
	actor, entity := actorID, id
	return s.auditor.Write(ctx, q, auditdomain.Event{
		TenantID: tenantID, ActorUserID: &actor, Action: action,
		EntityType: "leave_type", EntityID: &entity, Before: before, After: after, RequestID: requestID, IP: ip,
	})
}
