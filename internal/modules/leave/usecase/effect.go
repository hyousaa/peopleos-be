package usecase

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/port"
	notificationport "github.com/hyousaa/peopleos-be/internal/modules/notification/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

type Effect struct {
	repo      port.Repository
	notifier  notificationport.Notifier
	telemetry telemetry.Emitter
}

func NewEffect(repo port.Repository, notifier notificationport.Notifier, emitters ...telemetry.Emitter) *Effect {
	effect := &Effect{repo: repo, notifier: notifier}
	if len(emitters) > 0 {
		effect.telemetry = emitters[0]
	}
	return effect
}

func (e *Effect) Apply(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) error {
	employeeID, payload, err := e.repo.InstanceForEffect(ctx, q, tenantID, instanceID)
	if errors.Is(err, domain.ErrInstanceNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var body struct {
		LeaveTypeID uuid.UUID `json:"leave_type_id"`
		StartDate   string    `json:"start_date"`
		Days        float64   `json:"days"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return domain.ErrBalanceMissing
	}
	leaveType, err := e.repo.TypeByID(ctx, q, tenantID, body.LeaveTypeID)
	if err != nil {
		return err
	}
	balance, err := e.repo.BalanceFor(ctx, q, tenantID, employeeID, leaveType.ID, yearOf(body.StartDate))
	if err != nil {
		return err
	}
	if !balance.Found {
		return domain.ErrBalanceMissing
	}
	if err := e.repo.Debit(ctx, q, tenantID, balance.ID, balance.Version, body.Days, instanceID, "leave:"+instanceID.String()); err != nil {
		return err
	}
	if e.telemetry != nil {
		e.telemetry.Emit(ctx, "leave_approved", map[string]any{"leave_type": leaveType.Name, "duration_days": body.Days})
	}
	if e.notifier != nil {
		userID, ok, err := e.repo.EmployeeUser(ctx, q, tenantID, employeeID)
		if err != nil {
			return err
		}
		if ok {
			if err := e.notifier.Notify(ctx, q, tenantID, userID, "leave_approved", map[string]any{
				"instance_id": instanceID, "leave_type_id": leaveType.ID, "days": body.Days,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
