package postgres

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) ListTypes(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.LeaveType, error) {
	rows, err := q.Query(ctx, `SELECT id, tenant_id, name, annual_days FROM leave_types
		WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY lower(name)`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var types []domain.LeaveType
	for rows.Next() {
		var leaveType domain.LeaveType
		if err := rows.Scan(&leaveType.ID, &leaveType.TenantID, &leaveType.Name, &leaveType.AnnualDays); err != nil {
			return nil, err
		}
		types = append(types, leaveType)
	}
	return types, rows.Err()
}

func (r *Repository) CreateType(ctx context.Context, q database.Querier, leaveType domain.LeaveType) error {
	_, err := q.Exec(ctx, `INSERT INTO leave_types (id, tenant_id, name, annual_days) VALUES ($1, $2, $3, $4)`,
		leaveType.ID, leaveType.TenantID, leaveType.Name, leaveType.AnnualDays)
	return err
}

func (r *Repository) UpdateType(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, name *string, annualDays *float64) error {
	if name != nil {
		if _, err := q.Exec(ctx, `UPDATE leave_types SET name = $1 WHERE tenant_id = $2 AND id = $3 AND deleted_at IS NULL`, *name, tenantID, id); err != nil {
			return err
		}
	}
	if annualDays != nil {
		if _, err := q.Exec(ctx, `UPDATE leave_types SET annual_days = $1 WHERE tenant_id = $2 AND id = $3 AND deleted_at IS NULL`, *annualDays, tenantID, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) SoftDeleteType(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE leave_types SET deleted_at = now() WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id)
	return err
}

func (r *Repository) CountBalancesForType(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM leave_balances WHERE tenant_id = $1 AND leave_type_id = $2`, tenantID, id).Scan(&count)
	return count, err
}

func (r *Repository) Balances(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, year int) ([]domain.Balance, error) {
	rows, err := q.Query(ctx, `
		SELECT t.id, t.name, COALESCE(b.remaining, 0)
		FROM leave_types t
		LEFT JOIN leave_balances b ON b.tenant_id = t.tenant_id AND b.leave_type_id = t.id
			AND b.employee_id = $2 AND b.year = $3
		WHERE t.tenant_id = $1 AND t.deleted_at IS NULL
		ORDER BY lower(t.name)
	`, tenantID, employeeID, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var balances []domain.Balance
	for rows.Next() {
		var balance domain.Balance
		if err := rows.Scan(&balance.LeaveTypeID, &balance.Name, &balance.Remaining); err != nil {
			return nil, err
		}
		balances = append(balances, balance)
	}
	return balances, rows.Err()
}

func (r *Repository) TypeByID(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.LeaveType, error) {
	var leaveType domain.LeaveType
	err := q.QueryRow(ctx, `SELECT id, tenant_id, name, annual_days FROM leave_types
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, id).
		Scan(&leaveType.ID, &leaveType.TenantID, &leaveType.Name, &leaveType.AnnualDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LeaveType{}, domain.ErrTypeNotFound
	}
	return leaveType, err
}

func (r *Repository) BalanceFor(ctx context.Context, q database.Querier, tenantID, employeeID, typeID uuid.UUID, year int) (port.BalanceRow, error) {
	var row port.BalanceRow
	err := q.QueryRow(ctx, `
		SELECT id, remaining, version FROM leave_balances
		WHERE tenant_id = $1 AND employee_id = $2 AND leave_type_id = $3 AND year = $4
		FOR UPDATE
	`, tenantID, employeeID, typeID, year).Scan(&row.ID, &row.Remaining, &row.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return port.BalanceRow{}, nil
	}
	if err != nil {
		return port.BalanceRow{}, err
	}
	row.Found = true
	return row, nil
}

func (r *Repository) EnsureBalance(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, leaveType domain.LeaveType, year int) (port.BalanceRow, error) {
	balanceID := ids.New()
	if _, err := q.Exec(ctx, `
		INSERT INTO leave_balances (id, tenant_id, employee_id, leave_type_id, year, remaining, version)
		VALUES ($1, $2, $3, $4, $5, $6, 0)
		ON CONFLICT (employee_id, leave_type_id, year) DO NOTHING
	`, balanceID, tenantID, employeeID, leaveType.ID, year, leaveType.AnnualDays); err != nil {
		return port.BalanceRow{}, err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO leave_transactions (tenant_id, balance_id, delta_days, reason, idempotency_key)
		SELECT $1, id, $3, 'grant', $4 FROM leave_balances
		WHERE tenant_id = $1 AND employee_id = $2 AND leave_type_id = $5 AND year = $6
		ON CONFLICT (idempotency_key) DO NOTHING
	`, tenantID, employeeID, leaveType.AnnualDays, grantKey(employeeID, leaveType.ID, year), leaveType.ID, year); err != nil {
		return port.BalanceRow{}, err
	}
	return r.BalanceFor(ctx, q, tenantID, employeeID, leaveType.ID, year)
}

func (r *Repository) Debit(ctx context.Context, q database.Querier, tenantID, balanceID uuid.UUID, expectedVersion int, days float64, instanceID uuid.UUID, key string) error {
	inserted, err := insertTransaction(ctx, q, tenantID, balanceID, -days, "approval", &instanceID, key)
	if err != nil {
		return err
	}
	if !inserted {
		return nil
	}
	tag, err := q.Exec(ctx, `
		UPDATE leave_balances SET remaining = remaining - $1, version = version + 1
		WHERE tenant_id = $2 AND id = $3 AND version = $4 AND remaining >= $1
	`, days, tenantID, balanceID, expectedVersion)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrInsufficientBalance
	}
	return nil
}

func (r *Repository) Credit(ctx context.Context, q database.Querier, tenantID, balanceID uuid.UUID, days float64, instanceID uuid.UUID, key string) error {
	inserted, err := insertTransaction(ctx, q, tenantID, balanceID, days, "reversal", &instanceID, key)
	if err != nil {
		return err
	}
	if !inserted {
		return nil
	}
	_, err = q.Exec(ctx, `UPDATE leave_balances SET remaining = remaining + $1, version = version + 1
		WHERE tenant_id = $2 AND id = $3`, days, tenantID, balanceID)
	return err
}

func insertTransaction(ctx context.Context, q database.Querier, tenantID, balanceID uuid.UUID, delta float64, reason string, instanceID *uuid.UUID, key string) (bool, error) {
	tag, err := q.Exec(ctx, `
		INSERT INTO leave_transactions (tenant_id, balance_id, delta_days, reason, instance_id, idempotency_key)
		VALUES ($1, $2, $3, $4::leave_transaction_reason, $5, $6)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, tenantID, balanceID, delta, reason, instanceID, key)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) ApprovedOverlap(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID, startDate, endDate string) (bool, error) {
	var overlap bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM workflow_instances wi
			WHERE wi.tenant_id = $1 AND wi.request_type = 'leave' AND wi.status = 'approved'
			  AND wi.requester_employee_id = $2
			  AND (wi.payload->>'start_date') <= $4 AND (wi.payload->>'end_date') >= $3
		)
	`, tenantID, employeeID, startDate, endDate).Scan(&overlap)
	return overlap, err
}

func (r *Repository) History(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) ([]domain.HistoryItem, error) {
	rows, err := q.Query(ctx, `
		SELECT id, (payload->>'leave_type_id')::uuid, payload->>'start_date', payload->>'end_date',
			COALESCE((payload->>'days')::numeric, 0), status::text
		FROM workflow_instances
		WHERE tenant_id = $1 AND request_type = 'leave' AND requester_employee_id = $2
		ORDER BY created_at DESC
	`, tenantID, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []domain.HistoryItem
	for rows.Next() {
		var item domain.HistoryItem
		if err := rows.Scan(&item.InstanceID, &item.LeaveTypeID, &item.StartDate, &item.EndDate, &item.Days, &item.Status); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) EmployeeForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (uuid.UUID, string, error) {
	var id uuid.UUID
	var status string
	err := q.QueryRow(ctx, `SELECT id, status::text FROM employees
		WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL`, tenantID, userID).Scan(&id, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", domain.ErrRequesterMissing
	}
	return id, status, err
}

func (r *Repository) EmployeeUser(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (uuid.UUID, bool, error) {
	var userID *uuid.UUID
	err := q.QueryRow(ctx, `SELECT user_id FROM employees WHERE tenant_id = $1 AND id = $2`, tenantID, employeeID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil || userID == nil {
		return uuid.Nil, false, err
	}
	return *userID, true, nil
}

func (r *Repository) DefinitionIDByName(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `
		SELECT d.id FROM workflow_definitions d
		JOIN workflow_versions v ON v.tenant_id = d.tenant_id AND v.definition_id = d.id
		WHERE d.tenant_id = $1 AND lower(d.name) = lower($2) AND v.is_active
		LIMIT 1
	`, tenantID, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrWorkflowNotConfigured
	}
	return id, err
}

func (r *Repository) InstanceForEffect(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) (uuid.UUID, []byte, error) {
	var employeeID uuid.UUID
	var payload []byte
	err := q.QueryRow(ctx, `SELECT requester_employee_id, payload FROM workflow_instances
		WHERE tenant_id = $1 AND id = $2 AND request_type = 'leave'`, tenantID, instanceID).Scan(&employeeID, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, domain.ErrInstanceNotFound
	}
	return employeeID, payload, err
}

func (r *Repository) InstanceForCancel(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) (domain.HistoryItem, uuid.UUID, error) {
	var item domain.HistoryItem
	var requester uuid.UUID
	err := q.QueryRow(ctx, `
		SELECT id, (payload->>'leave_type_id')::uuid, payload->>'start_date', payload->>'end_date',
			COALESCE((payload->>'days')::numeric, 0), status::text, requester_employee_id
		FROM workflow_instances
		WHERE tenant_id = $1 AND id = $2 AND request_type = 'leave'
	`, tenantID, instanceID).Scan(&item.InstanceID, &item.LeaveTypeID, &item.StartDate, &item.EndDate, &item.Days, &item.Status, &requester)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.HistoryItem{}, uuid.Nil, domain.ErrInstanceNotFound
	}
	return item, requester, err
}

func (r *Repository) CancelInstance(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) error {
	if _, err := q.Exec(ctx, `UPDATE workflow_instances SET status = 'cancelled', updated_at = now()
		WHERE tenant_id = $1 AND id = $2`, tenantID, instanceID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE approval_tasks SET status = 'cancelled'
		WHERE tenant_id = $1 AND instance_id = $2 AND status = 'pending'`, tenantID, instanceID)
	return err
}

func grantKey(employeeID, typeID uuid.UUID, year int) string {
	return "grant:" + employeeID.String() + ":" + typeID.String() + ":" + strconv.Itoa(year)
}
