package usecase

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	"github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/employee/port"
	requestusecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

const readPermission = "employee:read"

type CreateInput struct {
	Number       string
	WorkEmail    string
	FullName     string
	DepartmentID uuid.UUID
	PositionID   uuid.UUID
	ManagerID    *uuid.UUID
	UserID       *uuid.UUID
	Status       string
	HiredOn      string
}

type Service struct {
	repo      port.Repository
	scopes    authport.ScopeReader
	auditor   auditport.Writer
	tx        database.Transactor
	requests  *requestusecase.Service
	telemetry telemetry.Emitter
}

func (s *Service) SetTelemetry(emitter telemetry.Emitter) {
	s.telemetry = emitter
}

func NewService(repo port.Repository, scopes authport.ScopeReader, auditor auditport.Writer, tx database.Transactor, requests *requestusecase.Service) *Service {
	return &Service{repo: repo, scopes: scopes, auditor: auditor, tx: tx, requests: requests}
}

func (s *Service) Create(ctx context.Context, tenantID, actorID uuid.UUID, input CreateInput, requestID string, ip net.IP) (domain.Employee, error) {
	number := strings.TrimSpace(input.Number)
	email := strings.TrimSpace(input.WorkEmail)
	name := strings.TrimSpace(input.FullName)
	if number == "" || email == "" || name == "" || input.HiredOn == "" {
		return domain.Employee{}, domain.ErrInvalidEmployeeInput
	}
	hiredOn, err := parseDate(input.HiredOn)
	if err != nil {
		return domain.Employee{}, domain.ErrInvalidEmployeeInput
	}
	var employee domain.Employee
	err = s.tx.WithinTx(ctx, func(q database.Querier) error {
		if ok, err := s.repo.DepartmentExists(ctx, q, tenantID, input.DepartmentID); err != nil {
			return err
		} else if !ok {
			return domain.ErrDepartmentNotFound
		}
		if ok, err := s.repo.PositionExists(ctx, q, tenantID, input.PositionID); err != nil {
			return err
		} else if !ok {
			return domain.ErrPositionNotFound
		}
		if input.ManagerID != nil {
			if ok, err := s.repo.EmployeeExists(ctx, q, tenantID, *input.ManagerID); err != nil {
				return err
			} else if !ok {
				return domain.ErrManagerNotFound
			}
		}
		employee = domain.Employee{
			ID:           ids.New(),
			TenantID:     tenantID,
			Number:       number,
			WorkEmail:    email,
			FullName:     name,
			DepartmentID: input.DepartmentID,
			PositionID:   input.PositionID,
			ManagerID:    input.ManagerID,
			UserID:       input.UserID,
			Status:       input.Status,
			HiredOn:      hiredOn,
		}
		if err := s.repo.Create(ctx, q, employee); err != nil {
			return translate(err)
		}
		if err := s.repo.CreateEmploymentHistory(ctx, q, employee); err != nil {
			return err
		}
		entity := employee.ID
		return s.auditor.Write(ctx, q, auditdomain.Event{
			TenantID:    tenantID,
			ActorUserID: &actorID,
			Action:      "employee.created",
			EntityType:  "employee",
			EntityID:    &entity,
			After: map[string]any{
				"employee_number": employee.Number,
				"work_email":      employee.WorkEmail,
				"full_name":       employee.FullName,
				"department_id":   employee.DepartmentID,
				"position_id":     employee.PositionID,
				"manager_id":      employee.ManagerID,
			},
			RequestID: requestID,
			IP:        ip,
		})
	})
	if err == nil && s.telemetry != nil {
		s.telemetry.Emit(ctx, "employee_created", map[string]any{"department_id": employee.DepartmentID})
	}
	return employee, err
}

func (s *Service) List(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, filter domain.Filter) ([]domain.Employee, int, error) {
	scope, err := s.scopeFor(ctx, q, tenantID, actorID)
	if err != nil {
		return nil, 0, err
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PerPage < 1 || filter.PerPage > 100 {
		filter.PerPage = 20
	}
	return s.repo.List(ctx, q, tenantID, scope, filter)
}

func (s *Service) Get(ctx context.Context, q database.Querier, tenantID, actorID, id uuid.UUID) (domain.Employee, error) {
	employee, err := s.repo.Get(ctx, q, tenantID, id)
	if err != nil {
		return domain.Employee{}, err
	}
	if err := s.authorize(ctx, q, tenantID, actorID, employee); err != nil {
		return domain.Employee{}, err
	}
	return employee, nil
}

func (s *Service) History(ctx context.Context, q database.Querier, tenantID, actorID, id uuid.UUID) ([]domain.HistoryEntry, error) {
	if _, err := s.Get(ctx, q, tenantID, actorID, id); err != nil {
		return nil, err
	}
	return s.repo.History(ctx, q, tenantID, id)
}

func (s *Service) authorize(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, employee domain.Employee) error {
	scopes, err := s.scopes.ScopesFor(ctx, tenantID, actorID, readPermission)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		switch scope {
		case "tenant":
			return nil
		case "own":
			if employee.UserID != nil && *employee.UserID == actorID {
				return nil
			}
		case "department":
			own, err := s.repo.FindByUserID(ctx, q, tenantID, actorID)
			if errors.Is(err, domain.ErrEmployeeNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if employee.ID == own.ID {
				return nil
			}
			managed, err := s.repo.DepartmentManagedBy(ctx, q, tenantID, employee.DepartmentID, own.ID)
			if err != nil {
				return err
			}
			if managed {
				return nil
			}
		}
	}
	return domain.ErrForbidden
}

func (s *Service) scopeFor(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID) (domain.Scope, error) {
	scopes, err := s.scopes.ScopesFor(ctx, tenantID, actorID, readPermission)
	if err != nil {
		return domain.Scope{}, err
	}
	var result domain.Scope
	own, ownErr := s.repo.FindByUserID(ctx, q, tenantID, actorID)
	if ownErr != nil && !errors.Is(ownErr, domain.ErrEmployeeNotFound) {
		return domain.Scope{}, ownErr
	}
	for _, scope := range scopes {
		switch scope {
		case "tenant":
			result.All = true
		case "own":
			if ownErr == nil {
				id := own.ID
				result.OwnEmployeeID = &id
			}
		case "department":
			if ownErr == nil {
				id := own.ID
				result.ManagedBy = &id
			}
		}
	}
	if !result.All && result.OwnEmployeeID == nil && result.ManagedBy == nil {
		return domain.Scope{}, domain.ErrForbidden
	}
	return result, nil
}

func parseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", value)
}

func translate(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrEmployeeExists
	}
	return err
}
