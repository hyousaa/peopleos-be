package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestWorkflowAndRequestSchema(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenant := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "workflow tenant"); err != nil {
		t.Fatal(err)
	}
	deptID, posID := uuid.New(), uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, deptID, tenant, "HR"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, posID, tenant, "HR Lead"); err != nil {
		t.Fatal(err)
	}
	requester := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, requester, tenant, "WF-1", "wf1@example.test", "Requester", deptID, posID); err != nil {
		t.Fatal(err)
	}

	definition := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, $3)`, definition, tenant, "onboarding flow"); err != nil {
		t.Fatal(err)
	}
	version := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 1, true)`, version, tenant, definition); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 2, true)`, uuid.New(), tenant, definition); err == nil {
		t.Fatal("a definition must have at most one active version")
	}

	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, 'manager')`, uuid.New(), tenant, version); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, 'manager')`, uuid.New(), tenant, version); err == nil {
		t.Fatal("duplicate step order must fail")
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 0, 'manager')`, uuid.New(), tenant, version); err == nil {
		t.Fatal("step order must be greater than zero")
	}

	instance := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO workflow_instances (id, tenant_id, workflow_definition_id, workflow_version_id, request_type, requester_employee_id, status, payload) VALUES ($1, $2, $3, $4, 'onboarding', $5, 'draft', '{}')`, instance, tenant, definition, version, requester); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO approval_tasks (id, tenant_id, instance_id, step_order, approver_employee_id, status) VALUES ($1, $2, $3, 1, $4, 'pending')`, uuid.New(), tenant, instance, requester); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO approval_tasks (id, tenant_id, instance_id, step_order, approver_employee_id, status) VALUES ($1, $2, $3, 1, $4, 'pending')`, uuid.New(), tenant, instance, requester); err == nil {
		t.Fatal("duplicate task step must fail")
	}

	var stepStatus string
	if err := h.Pool.QueryRow(ctx, `SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = 'task_status' ORDER BY enumsortorder LIMIT 1`).Scan(&stepStatus); err != nil {
		t.Fatal(err)
	}
	if stepStatus != "pending" {
		t.Fatalf("first task_status = %q", stepStatus)
	}
}
