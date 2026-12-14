package usecase

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Effect struct {
	repo port.Repository
}

func NewEffect(repo port.Repository) *Effect {
	return &Effect{repo: repo}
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
	return e.repo.Debit(ctx, q, tenantID, balance.ID, balance.Version, body.Days, instanceID, "leave:"+instanceID.String())
}
