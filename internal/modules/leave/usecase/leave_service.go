package usecase

import (
	"context"
	"encoding/json"
	"net"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/port"
	notificationport "github.com/hyousaa/peopleos-be/internal/modules/notification/port"
	requestdomain "github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	requestusecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

const leaveWorkflowName = "Leave"

type Service struct {
	repo      port.Repository
	requests  *requestusecase.Service
	auditor   auditport.Writer
	tx        database.Transactor
	notifier  notificationport.Notifier
	telemetry telemetry.Emitter
}

func (s *Service) SetTelemetry(emitter telemetry.Emitter) {
	s.telemetry = emitter
}

func NewService(repo port.Repository, requests *requestusecase.Service, auditor auditport.Writer, tx database.Transactor) *Service {
	return &Service{repo: repo, requests: requests, auditor: auditor, tx: tx}
}

func (s *Service) SetNotifier(notifier notificationport.Notifier) {
	s.notifier = notifier
}

func (s *Service) notifyCancel(ctx context.Context, q database.Querier, tenantID, employeeID, instanceID uuid.UUID) error {
	if s.notifier == nil {
		return nil
	}
	userID, ok, err := s.repo.EmployeeUser(ctx, q, tenantID, employeeID)
	if err != nil || !ok {
		return err
	}
	return s.notifier.Notify(ctx, q, tenantID, userID, "request_cancelled", map[string]any{
		"instance_id": instanceID, "request_type": "leave", "status": "cancelled",
	})
}

func (s *Service) Balances(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) ([]domain.Balance, error) {
	employeeID, _, err := s.repo.EmployeeForUser(ctx, q, tenantID, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.Balances(ctx, q, tenantID, employeeID, time.Now().Year())
}

func (s *Service) Submit(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, input domain.RequestInput, requestID string, ip net.IP) (requestdomain.Instance, error) {
	start, err := time.Parse("2006-01-02", input.StartDate)
	if err != nil {
		return requestdomain.Instance{}, domain.ErrInvalidDates
	}
	end, err := time.Parse("2006-01-02", input.EndDate)
	if err != nil {
		return requestdomain.Instance{}, domain.ErrInvalidDates
	}
	if start.After(end) {
		return requestdomain.Instance{}, domain.ErrInvalidDates
	}
	days := WorkingDays(start, end)
	if days == 0 {
		return requestdomain.Instance{}, domain.ErrNonWorkingRange
	}
	employeeID, status, err := s.repo.EmployeeForUser(ctx, q, tenantID, userID)
	if err != nil {
		return requestdomain.Instance{}, err
	}
	if status != "active" {
		return requestdomain.Instance{}, domain.ErrRequesterInactive
	}
	leaveType, err := s.repo.TypeByID(ctx, q, tenantID, input.LeaveTypeID)
	if err != nil {
		return requestdomain.Instance{}, err
	}
	overlap, err := s.repo.ApprovedOverlap(ctx, q, tenantID, employeeID, input.StartDate, input.EndDate)
	if err != nil {
		return requestdomain.Instance{}, err
	}
	if overlap {
		return requestdomain.Instance{}, domain.ErrOverlap
	}
	balance, err := s.repo.EnsureBalance(ctx, q, tenantID, employeeID, leaveType, start.Year())
	if err != nil {
		return requestdomain.Instance{}, err
	}
	if balance.Remaining < days {
		return requestdomain.Instance{}, domain.ErrInsufficientBalance
	}
	definitionID, err := s.repo.DefinitionIDByName(ctx, q, tenantID, leaveWorkflowName)
	if err != nil {
		return requestdomain.Instance{}, err
	}
	payload, err := json.Marshal(map[string]any{
		"leave_type_id": input.LeaveTypeID,
		"start_date":    input.StartDate,
		"end_date":      input.EndDate,
		"days":          days,
	})
	if err != nil {
		return requestdomain.Instance{}, err
	}
	instance, err := s.requests.Submit(ctx, tenantID, userID, requestusecase.SubmitInput{
		DefinitionID: definitionID,
		RequestType:  "leave",
		Payload:      payload,
	}, requestID, ip)
	if err == nil && s.telemetry != nil {
		s.telemetry.Emit(ctx, "leave_requested", map[string]any{"leave_type": leaveType.Name, "duration_days": days})
	}
	return instance, err
}

func (s *Service) History(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) ([]domain.HistoryItem, error) {
	employeeID, _, err := s.repo.EmployeeForUser(ctx, q, tenantID, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.History(ctx, q, tenantID, employeeID)
}

func (s *Service) Cancel(ctx context.Context, q database.Querier, tenantID, userID, instanceID uuid.UUID, requestID string, ip net.IP) (domain.HistoryItem, error) {
	employeeID, _, err := s.repo.EmployeeForUser(ctx, q, tenantID, userID)
	if err != nil {
		return domain.HistoryItem{}, err
	}
	item, requester, err := s.repo.InstanceForCancel(ctx, q, tenantID, instanceID)
	if err != nil {
		return domain.HistoryItem{}, err
	}
	if requester != employeeID {
		return domain.HistoryItem{}, domain.ErrNotRequester
	}
	switch item.Status {
	case "submitted", "in_review":
		if err := s.repo.CancelInstance(ctx, q, tenantID, instanceID); err != nil {
			return domain.HistoryItem{}, err
		}
	case "approved":
		year := yearOf(item.StartDate)
		balance, err := s.repo.BalanceFor(ctx, q, tenantID, employeeID, item.LeaveTypeID, year)
		if err != nil {
			return domain.HistoryItem{}, err
		}
		if !balance.Found {
			return domain.HistoryItem{}, domain.ErrBalanceMissing
		}
		if err := s.repo.Credit(ctx, q, tenantID, balance.ID, item.Days, instanceID, "reversal:"+instanceID.String()); err != nil {
			return domain.HistoryItem{}, err
		}
		if err := s.repo.CancelInstance(ctx, q, tenantID, instanceID); err != nil {
			return domain.HistoryItem{}, err
		}
	default:
		return domain.HistoryItem{}, domain.ErrTerminal
	}
	item.Status = "cancelled"
	if err := s.notifyCancel(ctx, q, tenantID, employeeID, instanceID); err != nil {
		return domain.HistoryItem{}, err
	}
	actor, entity := userID, instanceID
	if err := s.auditor.Write(ctx, q, auditdomain.Event{
		TenantID: tenantID, ActorUserID: &actor, Action: "request.cancelled",
		EntityType: "workflow_instance", EntityID: &entity,
		After: map[string]any{"status": "cancelled"}, RequestID: requestID, IP: ip,
	}); err != nil {
		return domain.HistoryItem{}, err
	}
	return item, nil
}

func WorkingDays(start, end time.Time) float64 {
	days := 0
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		if weekday := day.Weekday(); weekday != time.Saturday && weekday != time.Sunday {
			days++
		}
	}
	return float64(days)
}

func yearOf(date string) int {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return time.Now().Year()
	}
	return parsed.Year()
}
