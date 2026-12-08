package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestOrganizationAndEmployeeSchema(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	tenantA := uuid.New()
	tenantB := uuid.New()
	for _, id := range []uuid.UUID{tenantA, tenantB} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, "tenant "+id.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, uuid.New(), id, "Engineering"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Pool.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, uuid.New(), id, "Engineer"); err != nil {
			t.Fatal(err)
		}
	}

	var deptA, posA uuid.UUID
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM departments WHERE tenant_id = $1`, tenantA).Scan(&deptA); err != nil {
		t.Fatal(err)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM positions WHERE tenant_id = $1`, tenantA).Scan(&posA); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, uuid.New(), tenantA, "engineering"); err == nil {
		t.Fatal("duplicate department name must fail")
	}
	if _, err := h.Pool.Exec(ctx, `UPDATE departments SET deleted_at = now() WHERE id = $1`, deptA); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, uuid.New(), tenantA, "Engineering"); err != nil {
		t.Fatalf("soft-deleted department must not block a new name: %v", err)
	}

	var deptB, posB uuid.UUID
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM departments WHERE tenant_id = $1`, tenantB).Scan(&deptB); err != nil {
		t.Fatal(err)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM positions WHERE tenant_id = $1`, tenantB).Scan(&posB); err != nil {
		t.Fatal(err)
	}
	empID := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, empID, tenantA, "EMP-1", "emp1@example.test", "Employee One", deptA, posA); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, uuid.New(), tenantA, "EMP-1", "other@example.test", "Other", deptA, posA); err == nil {
		t.Fatal("duplicate employee number in one tenant must fail")
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, uuid.New(), tenantB, "EMP-1", "other@example.test", "Other", deptB, posA); err == nil {
		t.Fatal("cross-tenant position reference must fail")
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', CURRENT_DATE)`, uuid.New(), tenantB, "EMP-1", "other@example.test", "Other", deptB, posB); err != nil {
		t.Fatalf("same employee number in another tenant must succeed: %v", err)
	}

	userID := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`, userID, tenantA, "link@example.test", "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `UPDATE employees SET user_id = $1 WHERE id = $2`, userID, empID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, user_id, status, hired_on) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'active', CURRENT_DATE)`, uuid.New(), tenantA, "EMP-2", "emp2@example.test", "Employee Two", deptA, posA, userID); err == nil {
		t.Fatal("a user must not link to two employees")
	}

	var status string
	if err := h.Pool.QueryRow(ctx, `SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = 'employee_status' ORDER BY enumsortorder LIMIT 1`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending_activation" {
		t.Fatalf("first employee_status = %q", status)
	}
}
