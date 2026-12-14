package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	notificationport "github.com/hyousaa/peopleos-be/internal/modules/notification/port"
	"github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/request/port"
	wfusecase "github.com/hyousaa/peopleos-be/internal/modules/workflow/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

const readPermission = "request:read"

type Service struct {
	repo      port.Repository
	scopes    authport.ScopeReader
	auditor   auditport.Writer
	tx        database.Transactor
	effect    port.ApprovalEffect
	notifier  notificationport.Notifier
	telemetry telemetry.Emitter
}

func (s *Service) SetTelemetry(emitter telemetry.Emitter) {
	s.telemetry = emitter
}

func (s *Service) SetEffect(effect port.ApprovalEffect) {
	s.effect = effect
}

func (s *Service) SetNotifier(notifier notificationport.Notifier) {
	s.notifier = notifier
}

func (s *Service) notifyEmployee(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, kind string, payload map[string]any) error {
	if s.notifier == nil {
		return nil
	}
	userID, ok, err := s.repo.EmployeeUser(ctx, q, tenantID, employeeID)
	if err != nil || !ok {
		return err
	}
	return s.notifier.Notify(ctx, q, tenantID, userID, kind, payload)
}

func NewService(repo port.Repository, scopes authport.ScopeReader, auditor auditport.Writer, tx database.Transactor) *Service {
	return &Service{repo: repo, scopes: scopes, auditor: auditor, tx: tx}
}

type SubmitInput struct {
	DefinitionID uuid.UUID
	RequestType  string
	SubjectID    *uuid.UUID
	Payload      json.RawMessage
}

func (s *Service) Submit(ctx context.Context, tenantID, actorID uuid.UUID, input SubmitInput, requestID string, ip net.IP) (domain.Instance, error) {
	if input.RequestType != "onboarding" && input.RequestType != "employee_change" && input.RequestType != "leave" {
		return domain.Instance{}, domain.ErrPayloadInvalid
	}
	payload, err := normalisePayload(input.Payload)
	if err != nil {
		return domain.Instance{}, err
	}
	if input.RequestType == "employee_change" && input.SubjectID == nil {
		return domain.Instance{}, domain.ErrPayloadInvalid
	}
	var instance domain.Instance
	err = s.tx.WithinTx(ctx, func(q database.Querier) error {
		requester, err := s.repo.EmployeeForUser(ctx, q, tenantID, actorID)
		if err != nil {
			return err
		}
		if requester.Status != "active" {
			return domain.ErrRequesterInactive
		}
		if input.SubjectID != nil {
			if _, err := s.repo.EmployeeByID(ctx, q, tenantID, *input.SubjectID); err != nil {
				return err
			}
		}
		version, err := s.repo.ActiveVersion(ctx, q, tenantID, input.DefinitionID)
		if err != nil {
			return err
		}
		if len(version.Steps) == 0 {
			return domain.ErrDefinitionUnusable
		}
		first, err := s.resolve(ctx, q, tenantID, version.Steps[0].Rule, requester)
		if err != nil {
			return err
		}
		if first == requester.ID {
			return domain.ErrSelfApproval
		}
		now := time.Now()
		instance = domain.Instance{
			ID: ids.New(), TenantID: tenantID, DefinitionID: input.DefinitionID, VersionID: version.ID,
			RequestType: input.RequestType, RequesterEmployeeID: requester.ID, SubjectEmployeeID: input.SubjectID,
			Status: domain.StatusSubmitted, Payload: payload, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.repo.CreateInstance(ctx, q, instance); err != nil {
			return err
		}
		if err := s.audit(ctx, q, tenantID, actorID, "request.submitted", instance.ID, map[string]any{
			"status": domain.StatusSubmitted, "workflow_version_id": version.ID,
		}, requestID, ip); err != nil {
			return err
		}
		if err := s.repo.CreateTask(ctx, q, domain.Task{
			ID: ids.New(), TenantID: tenantID, InstanceID: instance.ID, StepOrder: firstStepOrder(version.Steps),
			ApproverEmployeeID: first, Status: domain.TaskPending,
		}); err != nil {
			return err
		}
		if err := s.notifyEmployee(ctx, q, tenantID, first, "approval_task", map[string]any{
			"instance_id": instance.ID, "request_type": instance.RequestType, "step_order": firstStepOrder(version.Steps),
		}); err != nil {
			return err
		}
		if err := s.repo.UpdateInstanceStatus(ctx, q, tenantID, instance.ID, domain.StatusInReview); err != nil {
			return err
		}
		instance.Status = domain.StatusInReview
		return s.audit(ctx, q, tenantID, actorID, "request.in_review", instance.ID, map[string]any{
			"status": domain.StatusInReview, "step_order": firstStepOrder(version.Steps),
		}, requestID, ip)
	})
	if err == nil && s.telemetry != nil {
		s.telemetry.Emit(ctx, "request_submitted", map[string]any{"request_type": instance.RequestType})
	}
	return instance, err
}

func (s *Service) List(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, filter domain.Filter) ([]domain.Instance, int, error) {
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
	return s.repo.ListInstances(ctx, q, tenantID, scope, filter)
}

func (s *Service) Get(ctx context.Context, q database.Querier, tenantID, actorID, id uuid.UUID) (domain.Instance, []domain.Transition, error) {
	instance, err := s.repo.GetInstance(ctx, q, tenantID, id)
	if err != nil {
		return domain.Instance{}, nil, err
	}
	if err := s.authorize(ctx, q, tenantID, actorID, instance); err != nil {
		return domain.Instance{}, nil, err
	}
	transitions, err := s.repo.Transitions(ctx, q, tenantID, id)
	if err != nil {
		return domain.Instance{}, nil, err
	}
	return instance, transitions, nil
}

func (s *Service) Pending(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID) ([]domain.PendingTask, error) {
	employee, err := s.repo.EmployeeForUser(ctx, q, tenantID, actorID)
	if err != nil {
		return nil, err
	}
	return s.repo.PendingTasks(ctx, q, tenantID, employee.ID)
}

func (s *Service) Decide(ctx context.Context, tenantID, actorID, taskID uuid.UUID, approve bool, comment string, requestID string, ip net.IP) (domain.Task, domain.Instance, error) {
	if !approve && strings.TrimSpace(comment) == "" {
		return domain.Task{}, domain.Instance{}, domain.ErrReasonRequired
	}
	var task domain.Task
	var instance domain.Instance
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		actor, err := s.repo.EmployeeForUser(ctx, q, tenantID, actorID)
		if err != nil {
			return err
		}
		task, err = s.repo.GetTask(ctx, q, tenantID, taskID)
		if err != nil {
			return err
		}
		if task.ApproverEmployeeID != actor.ID {
			return domain.ErrNotApprover
		}
		if task.Status != domain.TaskPending {
			return domain.ErrTaskDecided
		}
		instance, err = s.repo.GetInstance(ctx, q, tenantID, task.InstanceID)
		if err != nil {
			return err
		}
		if instance.Status != domain.StatusInReview {
			return domain.ErrTerminal
		}
		decision := domain.TaskApproved
		if !approve {
			decision = domain.TaskRejected
		}
		updated, err := s.repo.DecideTask(ctx, q, tenantID, task.ID, task.Version, decision)
		if err != nil {
			return err
		}
		if !updated {
			return domain.ErrTaskDecided
		}
		if err := s.repo.AddDecision(ctx, q, tenantID, task.ID, actor.ID, decision, comment); err != nil {
			return err
		}
		task.Status = decision
		task.Version++
		if !approve {
			if err := s.repo.UpdateInstanceStatus(ctx, q, tenantID, instance.ID, domain.StatusRejected); err != nil {
				return err
			}
			instance.Status = domain.StatusRejected
			if err := s.notifyEmployee(ctx, q, tenantID, instance.RequesterEmployeeID, "request_rejected", map[string]any{
				"instance_id": instance.ID, "request_type": instance.RequestType, "status": domain.StatusRejected,
			}); err != nil {
				return err
			}
			return s.audit(ctx, q, tenantID, actorID, "request.rejected", instance.ID, map[string]any{
				"status": domain.StatusRejected, "reason": strings.TrimSpace(comment),
			}, requestID, ip)
		}

		requester, err := s.repo.EmployeeByID(ctx, q, tenantID, instance.RequesterEmployeeID)
		if err != nil {
			return err
		}
		steps, err := s.repo.VersionSteps(ctx, q, tenantID, instance.VersionID)
		if err != nil {
			return err
		}
		next, ok := nextStep(steps, task.StepOrder)
		if !ok {
			if err := s.repo.UpdateInstanceStatus(ctx, q, tenantID, instance.ID, domain.StatusApproved); err != nil {
				return err
			}
			instance.Status = domain.StatusApproved
			if s.effect != nil {
				if err := s.effect.Apply(ctx, q, tenantID, instance.ID); err != nil {
					return err
				}
			}
			if err := s.notifyEmployee(ctx, q, tenantID, instance.RequesterEmployeeID, "request_approved", map[string]any{
				"instance_id": instance.ID, "request_type": instance.RequestType, "status": domain.StatusApproved,
			}); err != nil {
				return err
			}
			return s.audit(ctx, q, tenantID, actorID, "request.approved", instance.ID, map[string]any{
				"status": domain.StatusApproved,
			}, requestID, ip)
		}
		approver, err := s.resolve(ctx, q, tenantID, next.Rule, requester)
		if err != nil {
			return err
		}
		if approver == instance.RequesterEmployeeID {
			return domain.ErrSelfApproval
		}
		if err := s.repo.CreateTask(ctx, q, domain.Task{
			ID: ids.New(), TenantID: tenantID, InstanceID: instance.ID, StepOrder: next.Order,
			ApproverEmployeeID: approver, Status: domain.TaskPending,
		}); err != nil {
			return err
		}
		if err := s.notifyEmployee(ctx, q, tenantID, approver, "approval_task", map[string]any{
			"instance_id": instance.ID, "request_type": instance.RequestType, "step_order": next.Order,
		}); err != nil {
			return err
		}
		return s.audit(ctx, q, tenantID, actorID, "request.step_approved", instance.ID, map[string]any{
			"status": domain.StatusInReview, "step_order": next.Order,
		}, requestID, ip)
	})
	if err == nil && s.telemetry != nil {
		decision := "approved"
		if !approve {
			decision = "rejected"
		}
		s.telemetry.Emit(ctx, "request_decision_recorded", map[string]any{
			"decision": decision, "step_order": task.StepOrder,
		})
		if instance.Status == domain.StatusApproved || instance.Status == domain.StatusRejected {
			s.telemetry.Emit(ctx, "request_completed", map[string]any{"final_status": instance.Status})
		}
	}
	return task, instance, err
}

func (s *Service) resolve(ctx context.Context, q database.Querier, tenantID uuid.UUID, rule string, requester domain.EmployeeRef) (uuid.UUID, error) {
	kind, value, err := wfusecase.ParseRule(strings.TrimSpace(rule))
	if err != nil {
		return uuid.Nil, domain.ErrApproverUnresolved
	}
	switch kind {
	case "manager":
		if requester.ManagerID == nil {
			return uuid.Nil, domain.ErrApproverUnresolved
		}
		manager, err := s.repo.EmployeeByID(ctx, q, tenantID, *requester.ManagerID)
		if err != nil {
			return uuid.Nil, domain.ErrApproverUnresolved
		}
		if manager.Status != "active" {
			return uuid.Nil, domain.ErrApproverUnresolved
		}
		return manager.ID, nil
	case "role":
		return s.repo.EmployeeForRole(ctx, q, tenantID, value)
	case "user":
		userID, err := uuid.Parse(value)
		if err != nil {
			return uuid.Nil, domain.ErrApproverUnresolved
		}
		return s.repo.EmployeeForUserID(ctx, q, tenantID, userID)
	default:
		return uuid.Nil, domain.ErrApproverUnresolved
	}
}

func (s *Service) authorize(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, instance domain.Instance) error {
	scopes, err := s.scopes.ScopesFor(ctx, tenantID, actorID, readPermission)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		switch scope {
		case "tenant":
			return nil
		case "own":
			actor, err := s.repo.EmployeeForUser(ctx, q, tenantID, actorID)
			if err != nil {
				return err
			}
			if instance.RequesterEmployeeID == actor.ID || (instance.SubjectEmployeeID != nil && *instance.SubjectEmployeeID == actor.ID) {
				return nil
			}
		case "department":
			actor, err := s.repo.EmployeeForUser(ctx, q, tenantID, actorID)
			if err != nil {
				return err
			}
			if instance.RequesterEmployeeID == actor.ID {
				return nil
			}
			managed, err := s.repo.RequesterInManagedDepartment(ctx, q, tenantID, instance.RequesterEmployeeID, actor.ID)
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
	actor, actorErr := s.repo.EmployeeForUser(ctx, q, tenantID, actorID)
	if actorErr != nil && !errors.Is(actorErr, domain.ErrRequesterMissing) {
		return domain.Scope{}, actorErr
	}
	for _, scope := range scopes {
		switch scope {
		case "tenant":
			result.All = true
		case "own":
			if actorErr == nil {
				id := actor.ID
				result.OwnEmployeeID = &id
			}
		case "department":
			if actorErr == nil {
				id := actor.ID
				result.ManagedBy = &id
			}
		}
	}
	if !result.All && result.OwnEmployeeID == nil && result.ManagedBy == nil {
		return domain.Scope{}, domain.ErrForbidden
	}
	return result, nil
}

func (s *Service) audit(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, action string, instanceID uuid.UUID, after map[string]any, requestID string, ip net.IP) error {
	actor, entity := actorID, instanceID
	return s.auditor.Write(ctx, q, auditdomain.Event{
		TenantID: tenantID, ActorUserID: &actor, Action: action, EntityType: "workflow_instance",
		EntityID: &entity, After: after, RequestID: requestID, IP: ip,
	})
}

func normalisePayload(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(raw) || !strings.HasPrefix(trimmed, "{") {
		return nil, domain.ErrPayloadInvalid
	}
	return raw, nil
}

func firstStepOrder(steps []domain.Step) int {
	return steps[0].Order
}

func nextStep(steps []domain.Step, after int) (domain.Step, bool) {
	for _, step := range steps {
		if step.Order > after {
			return step, true
		}
	}
	return domain.Step{}, false
}
