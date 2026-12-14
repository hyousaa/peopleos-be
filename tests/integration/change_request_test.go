package integration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	emppostgres "github.com/hyousaa/peopleos-be/internal/modules/employee/adapter/postgres"
	empdomain "github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	empusecase "github.com/hyousaa/peopleos-be/internal/modules/employee/usecase"
	reqpostgres "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/postgres"
	reqport "github.com/hyousaa/peopleos-be/internal/modules/request/port"
	requsecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type changeFixture struct {
	h          *Harness
	employees  *empusecase.Service
	requests   *requsecase.Service
	tenant     uuid.UUID
	requester  uuid.UUID
	requesterE uuid.UUID
	manager    uuid.UUID
}

func newChangeFixture(t *testing.T) *changeFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "change tenant")
	dept := uuid.New()
	mustExec(t, h, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering")
	position := uuid.New()
	mustExec(t, h, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer")

	manager := newUser(t, h, tenant, "tenant")
	managerE := newEmployee(t, h, tenant, dept, position, "E-MGR", &manager, nil, "active")
	requester := newUser(t, h, tenant, "own")
	requesterE := newEmployee(t, h, tenant, dept, position, "E-REQ", &requester, &managerE, "active")

	definition := uuid.New()
	version := uuid.New()
	mustExec(t, h, `INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, 'Employee change')`, definition, tenant)
	mustExec(t, h, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 1, true)`,
		version, tenant, definition)
	mustExec(t, h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, 'manager')`,
		uuid.New(), tenant, version)

	auditor := auditpostgres.NewWriter(clock.Real{})
	requests := requsecase.NewService(reqpostgres.NewRepository(), authpostgres.NewScopeReader(h.Pool), auditor, database.NewTransactor(h.Pool))
	employeeRepo := emppostgres.NewRepository()
	employees := empusecase.NewService(employeeRepo, authpostgres.NewScopeReader(h.Pool), auditor, database.NewTransactor(h.Pool), requests)
	requests.SetEffect(reqport.Effects{empusecase.NewChangeEffect(employeeRepo, auditor, nil)})

	return &changeFixture{h: h, employees: employees, requests: requests, tenant: tenant, requester: requester, requesterE: requesterE, manager: manager}
}

func (f *changeFixture) approve(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %+v", pending)
	}
	if _, _, err := f.requests.Decide(ctx, f.tenant, f.manager, pending[0].ID, true, "ok", "req", nil); err != nil {
		t.Fatal(err)
	}
}

func TestChangeRequestAppliesOnlyAfterApproval(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	newName, _ := json.Marshal("Renamed Person")

	instanceID, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "full_name", newName, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := f.h.Pool.QueryRow(ctx, `SELECT full_name FROM employees WHERE id = $1`, f.requesterE).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before != "Employee E-REQ" {
		t.Fatalf("field changed before approval: %q", before)
	}

	f.approve(t)

	var after string
	if err := f.h.Pool.QueryRow(ctx, `SELECT full_name FROM employees WHERE id = $1`, f.requesterE).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != "Renamed Person" {
		t.Fatalf("field not applied: %q", after)
	}
	var changes int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM employee_changes WHERE employee_id = $1 AND instance_id = $2`,
		f.requesterE, instanceID).Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("employee_changes = %d", changes)
	}

	entries, err := f.employees.History(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range entries {
		if entry.Action == "employee.updated" && entry.After != nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("history = %+v", entries)
	}
}

func TestChangeRequestRejectionLeavesRecordUntouched(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	newName, _ := json.Marshal("Should Not Apply")
	if _, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "full_name", newName, "req", nil); err != nil {
		t.Fatal(err)
	}
	pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.requests.Decide(ctx, f.tenant, f.manager, pending[0].ID, false, "not approved", "req", nil); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := f.h.Pool.QueryRow(ctx, `SELECT full_name FROM employees WHERE id = $1`, f.requesterE).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Employee E-REQ" {
		t.Fatalf("rejected change applied: %q", name)
	}
	var changes int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM employee_changes WHERE employee_id = $1`, f.requesterE).Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 0 {
		t.Fatalf("employee_changes = %d", changes)
	}
}

func TestChangeRequestRefusesUnlistedFields(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	value, _ := json.Marshal("inactive")
	if _, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "status", value, "req", nil); !errors.Is(err, empdomain.ErrFieldNotAllowed) {
		t.Fatalf("status field: %v", err)
	}
	salary, _ := json.Marshal(1000)
	if _, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "salary", salary, "req", nil); !errors.Is(err, empdomain.ErrFieldNotAllowed) {
		t.Fatalf("salary field: %v", err)
	}
	badName, _ := json.Marshal("")
	if _, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "full_name", badName, "req", nil); !errors.Is(err, empdomain.ErrInvalidFieldValue) {
		t.Fatalf("empty name: %v", err)
	}
}

func TestChangeRequestRequiresConfiguredWorkflow(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	mustExec(t, f.h, `UPDATE workflow_versions SET is_active = false WHERE definition_id IN
		(SELECT id FROM workflow_definitions WHERE name = 'Employee change')`)
	value, _ := json.Marshal("Someone")
	if _, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "full_name", value, "req", nil); !errors.Is(err, empdomain.ErrWorkflowNotConfigured) {
		t.Fatalf("missing workflow: %v", err)
	}
}
