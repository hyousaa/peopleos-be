package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"net"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/employee/port"
	notificationport "github.com/hyousaa/peopleos-be/internal/modules/notification/port"
	requestusecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

const changeWorkflowName = "Employee change"

var changeableFields = map[string]bool{
	"full_name":     true,
	"work_email":    true,
	"department_id": true,
	"position_id":   true,
	"manager_id":    true,
}

func (s *Service) SubmitChange(ctx context.Context, q database.Querier, tenantID, actorID, employeeID uuid.UUID, field string, newValue json.RawMessage, requestID string, ip net.IP) (uuid.UUID, error) {
	if !changeableFields[field] {
		return uuid.Nil, domain.ErrFieldNotAllowed
	}
	target, err := s.repo.Get(ctx, q, tenantID, employeeID)
	if err != nil {
		return uuid.Nil, err
	}
	oldJSON, newJSON, err := changeValues(target, field, newValue)
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.validateReference(ctx, q, tenantID, field, newJSON); err != nil {
		return uuid.Nil, err
	}
	definitionID, err := s.repo.DefinitionIDByName(ctx, q, tenantID, changeWorkflowName)
	if err != nil {
		return uuid.Nil, err
	}
	payload, err := json.Marshal(map[string]any{
		"employee_id":   employeeID,
		"field":         field,
		"old_value":     oldJSON,
		"new_value":     newJSON,
		"actor_user_id": actorID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	instance, err := s.requests.Submit(ctx, tenantID, actorID, requestusecase.SubmitInput{
		DefinitionID: definitionID,
		RequestType:  "employee_change",
		SubjectID:    &employeeID,
		Payload:      payload,
	}, requestID, ip)
	if err != nil {
		return uuid.Nil, err
	}
	if s.telemetry != nil {
		s.telemetry.Emit(ctx, "employee_change_requested", map[string]any{"field_group": field})
	}
	return instance.ID, nil
}

func (s *Service) validateReference(ctx context.Context, q database.Querier, tenantID uuid.UUID, field string, value json.RawMessage) error {
	switch field {
	case "department_id":
		id, err := uuid.Parse(jsonString(value))
		if err != nil {
			return domain.ErrInvalidFieldValue
		}
		ok, err := s.repo.DepartmentExists(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrDepartmentNotFound
		}
	case "position_id":
		id, err := uuid.Parse(jsonString(value))
		if err != nil {
			return domain.ErrInvalidFieldValue
		}
		ok, err := s.repo.PositionExists(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrPositionNotFound
		}
	case "manager_id":
		if jsonString(value) == "" {
			return nil
		}
		id, err := uuid.Parse(jsonString(value))
		if err != nil {
			return domain.ErrInvalidFieldValue
		}
		ok, err := s.repo.EmployeeExists(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrManagerNotFound
		}
	}
	return nil
}

func changeValues(target domain.Employee, field string, newValue json.RawMessage) (json.RawMessage, json.RawMessage, error) {
	var oldValue any
	switch field {
	case "full_name":
		if jsonString(newValue) == "" {
			return nil, nil, domain.ErrInvalidFieldValue
		}
		oldValue = target.FullName
	case "work_email":
		if jsonString(newValue) == "" {
			return nil, nil, domain.ErrInvalidFieldValue
		}
		oldValue = target.WorkEmail
	case "department_id":
		if _, err := uuid.Parse(jsonString(newValue)); err != nil {
			return nil, nil, domain.ErrInvalidFieldValue
		}
		oldValue = target.DepartmentID
	case "position_id":
		if _, err := uuid.Parse(jsonString(newValue)); err != nil {
			return nil, nil, domain.ErrInvalidFieldValue
		}
		oldValue = target.PositionID
	case "manager_id":
		raw := jsonString(newValue)
		if raw != "" {
			if _, err := uuid.Parse(raw); err != nil {
				return nil, nil, domain.ErrInvalidFieldValue
			}
		}
		oldValue = target.ManagerID
	default:
		return nil, nil, domain.ErrFieldNotAllowed
	}
	oldJSON, err := json.Marshal(oldValue)
	if err != nil {
		return nil, nil, err
	}
	return oldJSON, newValue, nil
}

func jsonString(raw json.RawMessage) string {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}

type ChangeEffect struct {
	repo      port.Repository
	auditor   auditport.Writer
	notifier  notificationport.Notifier
	telemetry telemetry.Emitter
}

func NewChangeEffect(repo port.Repository, auditor auditport.Writer, notifier notificationport.Notifier, emitters ...telemetry.Emitter) *ChangeEffect {
	effect := &ChangeEffect{repo: repo, auditor: auditor, notifier: notifier}
	if len(emitters) > 0 {
		effect.telemetry = emitters[0]
	}
	return effect
}

func (e *ChangeEffect) Apply(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) error {
	employeeID, payload, err := e.repo.InstanceForChange(ctx, q, tenantID, instanceID)
	if errors.Is(err, domain.ErrInstanceNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var body struct {
		Field       string          `json:"field"`
		NewValue    json.RawMessage `json:"new_value"`
		ActorUserID string          `json:"actor_user_id"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return domain.ErrInvalidFieldValue
	}
	employee, err := e.repo.Get(ctx, q, tenantID, employeeID)
	if err != nil {
		return err
	}
	oldJSON, newJSON, err := changeValues(employee, body.Field, body.NewValue)
	if err != nil {
		return err
	}
	if err := e.repo.ApplyField(ctx, q, tenantID, employeeID, body.Field, jsonString(body.NewValue)); err != nil {
		return err
	}
	if err := e.repo.CreateChange(ctx, q, tenantID, employeeID, instanceID, body.Field, oldJSON, newJSON); err != nil {
		return err
	}
	entity := employeeID
	if err := e.auditor.Write(ctx, q, auditdomain.Event{
		TenantID: tenantID, Action: "employee.updated", EntityType: "employee", EntityID: &entity,
		Before: map[string]any{body.Field: json.RawMessage(oldJSON)},
		After:  map[string]any{body.Field: json.RawMessage(newJSON), "instance_id": instanceID.String()},
	}); err != nil {
		return err
	}
	if e.telemetry != nil {
		e.telemetry.Emit(ctx, "employee_change_applied", map[string]any{"field_group": body.Field})
	}
	if e.notifier != nil {
		var exclude *uuid.UUID
		if actorID, err := uuid.Parse(body.ActorUserID); err == nil {
			exclude = &actorID
		}
		if err := e.notifier.NotifyPermission(ctx, q, tenantID, "employee:read", "employee_change_applied", map[string]any{
			"employee_id": employeeID, "field": body.Field, "instance_id": instanceID,
		}, exclude); err != nil {
			return err
		}
	}
	return nil
}
