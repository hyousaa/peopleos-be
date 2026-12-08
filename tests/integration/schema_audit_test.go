package integration

import (
	"context"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

func TestAppendOnlyTablesAndLeaveConstraints(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenant := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "audit tenant"); err != nil {
		t.Fatal(err)
	}

	appURL, err := url.Parse(h.DBURL)
	if err != nil {
		t.Fatal(err)
	}
	appURL.User = url.UserPassword("peopleos_app", "peopleos_dev")
	app, err := database.Open(ctx, appURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	auditID := uuid.New()
	if _, err := app.Exec(ctx, `INSERT INTO audit_logs (id, tenant_id, action, entity_type) VALUES ($1, $2, $3, $4)`, auditID, tenant, "auth.login", "user"); err != nil {
		t.Fatalf("app role must insert audit logs: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE audit_logs SET action = 'changed' WHERE id = $1`, auditID); err == nil {
		t.Fatal("app role must not update audit logs")
	}
	if _, err := app.Exec(ctx, `DELETE FROM audit_logs WHERE id = $1`, auditID); err == nil {
		t.Fatal("app role must not delete audit logs")
	}

	deptID, posID, leaveTypeID := uuid.New(), uuid.New(), uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, deptID, tenant, "Ops"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, posID, tenant, "Ops Lead"); err != nil {
		t.Fatal(err)
	}
	employee := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, employee, tenant, "LV-1", "lv1@example.test", "Leave User", deptID, posID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO leave_types (id, tenant_id, name, annual_days) VALUES ($1, $2, $3, 20)`, leaveTypeID, tenant, "Annual"); err != nil {
		t.Fatal(err)
	}
	balance := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO leave_balances (id, tenant_id, employee_id, leave_type_id, year, remaining) VALUES ($1, $2, $3, $4, 2026, 20)`, balance, tenant, employee, leaveTypeID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO leave_transactions (id, tenant_id, balance_id, delta_days, reason, idempotency_key) VALUES ($1, $2, $3, 1, 'grant', $4)`, uuid.New(), tenant, balance, "grant-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO leave_transactions (id, tenant_id, balance_id, delta_days, reason, idempotency_key) VALUES ($1, $2, $3, 0, 'grant', $4)`, uuid.New(), tenant, balance, "grant-zero"); err == nil {
		t.Fatal("zero delta must fail")
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO leave_transactions (id, tenant_id, balance_id, delta_days, reason, idempotency_key) VALUES ($1, $2, $3, 1, 'grant', $4)`, uuid.New(), tenant, balance, "grant-1"); err == nil {
		t.Fatal("duplicate idempotency key must fail")
	}

	txID := uuid.New()
	if _, err := app.Exec(ctx, `INSERT INTO leave_transactions (id, tenant_id, balance_id, delta_days, reason, idempotency_key) VALUES ($1, $2, $3, 1, 'grant', $4)`, txID, tenant, balance, "grant-app"); err != nil {
		t.Fatalf("app role must insert leave transactions: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE leave_transactions SET delta_days = 2 WHERE id = $1`, txID); err == nil {
		t.Fatal("app role must not update leave transactions")
	}
	if _, err := app.Exec(ctx, `DELETE FROM leave_transactions WHERE id = $1`, txID); err == nil {
		t.Fatal("app role must not delete leave transactions")
	}

	var indexed int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE tablename = 'audit_logs' AND indexdef LIKE '%tenant_id%occurred_at%'`).Scan(&indexed); err != nil {
		t.Fatal(err)
	}
	if indexed == 0 {
		t.Fatal("missing audit_logs (tenant_id, occurred_at desc) index")
	}
}
