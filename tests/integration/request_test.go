package integration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	reqpostgres "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/postgres"
	reqdomain "github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	requsecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type requestFixture struct {
	h          *Harness
	svc        *requsecase.Service
	tenant     uuid.UUID
	dept       uuid.UUID
	position   uuid.UUID
	requester  uuid.UUID // user
	requesterE uuid.UUID
	manager    uuid.UUID // user
	managerE   uuid.UUID
	second     uuid.UUID // user for a named-user step
	secondE    uuid.UUID
	managerID  uuid.UUID
	definition uuid.UUID
}

func newRequestFixture(t *testing.T) *requestFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "request tenant")
	dept := uuid.New()
	mustExec(t, h, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering")
	position := uuid.New()
	mustExec(t, h, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer")

	manager := newUser(t, h, tenant, "tenant")
	managerE := newEmployee(t, h, tenant, dept, position, "E-MGR", &manager, nil, "active")
	requester := newUser(t, h, tenant, "own")
	requesterE := newEmployee(t, h, tenant, dept, position, "E-REQ", &requester, &managerE, "active")
	second := newUser(t, h, tenant, "tenant")
	secondE := newEmployee(t, h, tenant, dept, position, "E-SEC", &second, nil, "active")

	definition := uuid.New()
	version := uuid.New()
	mustExec(t, h, `INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, $3)`, definition, tenant, "Leave")
	mustExec(t, h, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 1, true)`,
		version, tenant, definition)
	mustExec(t, h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, 'manager')`,
		uuid.New(), tenant, version)
	mustExec(t, h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 2, $4)`,
		uuid.New(), tenant, version, "user:"+second.String())

	grantPermission(t, h, tenant, requester, "own", "request:read", "request:create")
	svc := requsecase.NewService(reqpostgres.NewRepository(), authpostgres.NewScopeReader(h.Pool), auditpostgres.NewWriter(clock.Real{}), database.NewTransactor(h.Pool))
	return &requestFixture{
		h: h, svc: svc, tenant: tenant, dept: dept, position: position,
		requester: requester, requesterE: requesterE, manager: manager, managerE: managerE,
		second: second, secondE: secondE, managerID: managerE, definition: definition,
	}
}

func mustExec(t *testing.T, h *Harness, query string, args ...any) {
	t.Helper()
	if _, err := h.Pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func grantPermission(t *testing.T, h *Harness, tenant, user uuid.UUID, scope string, keys ...string) {
	t.Helper()
	role := uuid.New()
	mustExec(t, h, `INSERT INTO roles (id, tenant_id, name, scope, is_active, is_system) VALUES ($1, $2, $3, $4::permission_scope, true, false)`,
		role, tenant, "role-"+role.String(), scope)
	for _, key := range keys {
		mustExec(t, h, `INSERT INTO role_permissions (tenant_id, role_id, permission_id)
			SELECT $1, $2, p.id FROM permissions p WHERE p.resource || ':' || p.action = $3`, tenant, role, key)
	}
	mustExec(t, h, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenant, user, role)
}

func newEmployee(t *testing.T, h *Harness, tenant, dept, position uuid.UUID, number string, userID, managerID *uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	mustExec(t, h, `INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, manager_id, user_id, status, hired_on)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::employee_status, current_date)`,
		id, tenant, number, number+"@example.test", "Employee "+number, dept, position, managerID, userID, status)
	return id
}

func (f *requestFixture) submit(t *testing.T, requestType string, subject *uuid.UUID) reqdomain.Instance {
	t.Helper()
	instance, err := f.svc.Submit(context.Background(), f.tenant, f.requester, requsecase.SubmitInput{
		DefinitionID: f.definition, RequestType: requestType, SubjectID: subject,
		Payload: json.RawMessage(`{"note":"demo"}`),
	}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	return instance
}

func TestSubmitPinsVersionAndCreatesFirstTask(t *testing.T) {
	f := newRequestFixture(t)
	instance := f.submit(t, "onboarding", nil)

	if instance.Status != reqdomain.StatusInReview {
		t.Fatalf("status = %q", instance.Status)
	}
	if instance.VersionID == uuid.Nil || instance.DefinitionID != f.definition {
		t.Fatalf("instance = %+v", instance)
	}
	var approver uuid.UUID
	var count int
	if err := f.h.Pool.QueryRow(context.Background(), `SELECT count(*), min(approver_employee_id::text)::uuid FROM approval_tasks WHERE instance_id = $1 AND status = 'pending'`,
		instance.ID).Scan(&count, &approver); err != nil {
		t.Fatal(err)
	}
	if count != 1 || approver != f.managerE {
		t.Fatalf("tasks = %d approver = %s", count, approver)
	}

	_, transitions, err := f.svc.Get(context.Background(), f.h.Pool, f.tenant, f.requester, instance.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(transitions) < 2 || transitions[0].Action != "request.submitted" {
		t.Fatalf("transitions = %+v", transitions)
	}
}

func TestOrderedApprovalAndSingleDecision(t *testing.T) {
	f := newRequestFixture(t)
	ctx := context.Background()
	instance := f.submit(t, "onboarding", nil)

	pending, err := f.svc.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].InstanceID != instance.ID {
		t.Fatalf("pending = %+v", pending)
	}

	if _, _, err := f.svc.Decide(ctx, f.tenant, f.requester, pending[0].ID, true, "", "req", nil); !errors.Is(err, reqdomain.ErrNotApprover) {
		t.Fatalf("non-approver: %v", err)
	}

	task, current, err := f.svc.Decide(ctx, f.tenant, f.manager, pending[0].ID, true, "ok", "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != reqdomain.TaskApproved || current.Status != reqdomain.StatusInReview {
		t.Fatalf("task = %+v instance = %+v", task, current)
	}

	if _, _, err := f.svc.Decide(ctx, f.tenant, f.manager, pending[0].ID, true, "again", "req", nil); !errors.Is(err, reqdomain.ErrTaskDecided) {
		t.Fatalf("second decision: %v", err)
	}

	secondPending, err := f.svc.Pending(ctx, f.h.Pool, f.tenant, f.second)
	if err != nil {
		t.Fatal(err)
	}
	if len(secondPending) != 1 || secondPending[0].StepOrder != 2 {
		t.Fatalf("second pending = %+v", secondPending)
	}
	_, final, err := f.svc.Decide(ctx, f.tenant, f.second, secondPending[0].ID, true, "", "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if final.Status != reqdomain.StatusApproved {
		t.Fatalf("final status = %q", final.Status)
	}
}

func TestRejectionRequiresReasonAndIsTerminal(t *testing.T) {
	f := newRequestFixture(t)
	ctx := context.Background()
	f.submit(t, "onboarding", nil)
	pending, err := f.svc.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Decide(ctx, f.tenant, f.manager, pending[0].ID, false, "  ", "req", nil); !errors.Is(err, reqdomain.ErrReasonRequired) {
		t.Fatalf("empty reason: %v", err)
	}
	_, rejected, err := f.svc.Decide(ctx, f.tenant, f.manager, pending[0].ID, false, "missing document", "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != reqdomain.StatusRejected {
		t.Fatalf("status = %q", rejected.Status)
	}
	var comment string
	if err := f.h.Pool.QueryRow(ctx, `SELECT comment FROM approval_histories WHERE task_id = $1`, pending[0].ID).Scan(&comment); err != nil {
		t.Fatal(err)
	}
	if comment != "missing document" {
		t.Fatalf("comment = %q", comment)
	}
	if _, _, err := f.svc.Decide(ctx, f.tenant, f.manager, pending[0].ID, true, "", "req", nil); !errors.Is(err, reqdomain.ErrTaskDecided) {
		t.Fatalf("decision on terminal task: %v", err)
	}
}

func TestInactiveRequesterAndMissingPayloadFields(t *testing.T) {
	f := newRequestFixture(t)
	ctx := context.Background()

	inactiveUser := newUser(t, f.h, f.tenant, "own")
	newEmployee(t, f.h, f.tenant, f.dept, f.position, "E-INACTIVE", &inactiveUser, nil, "inactive")
	if _, err := f.svc.Submit(ctx, f.tenant, inactiveUser, requsecase.SubmitInput{
		DefinitionID: f.definition, RequestType: "onboarding", Payload: json.RawMessage(`{}`),
	}, "req", nil); !errors.Is(err, reqdomain.ErrRequesterInactive) {
		t.Fatalf("inactive requester: %v", err)
	}
	if _, err := f.svc.Submit(ctx, f.tenant, f.requester, requsecase.SubmitInput{
		DefinitionID: f.definition, RequestType: "employee_change", Payload: json.RawMessage(`{}`),
	}, "req", nil); !errors.Is(err, reqdomain.ErrPayloadInvalid) {
		t.Fatalf("missing subject: %v", err)
	}
	if _, err := f.svc.Submit(ctx, f.tenant, f.requester, requsecase.SubmitInput{
		DefinitionID: f.definition, RequestType: "onboarding", Payload: json.RawMessage(`[]`),
	}, "req", nil); !errors.Is(err, reqdomain.ErrPayloadInvalid) {
		t.Fatalf("non-object payload: %v", err)
	}
}

func TestNewActiveVersionIsUsedByNewRequests(t *testing.T) {
	f := newRequestFixture(t)
	first := f.submit(t, "onboarding", nil)

	secondVersion := uuid.New()
	mustExec(t, f.h, `UPDATE workflow_versions SET is_active = false WHERE definition_id = $1`, f.definition)
	mustExec(t, f.h, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 2, true)`,
		secondVersion, f.tenant, f.definition)
	mustExec(t, f.h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, 'manager')`,
		uuid.New(), f.tenant, secondVersion)

	second := f.submit(t, "onboarding", nil)
	if second.VersionID != secondVersion {
		t.Fatalf("new request version = %s", second.VersionID)
	}
	if first.VersionID == second.VersionID {
		t.Fatal("running instance changed version")
	}
}

func TestRequestDetailIsScoped(t *testing.T) {
	f := newRequestFixture(t)
	ctx := context.Background()
	instance := f.submit(t, "onboarding", nil)

	if _, _, err := f.svc.Get(ctx, f.h.Pool, f.tenant, f.requester, instance.ID); err != nil {
		t.Fatalf("requester read: %v", err)
	}
	unrelated := newUser(t, f.h, f.tenant, "own")
	newEmployee(t, f.h, f.tenant, f.dept, f.position, "E-UNRELATED", &unrelated, nil, "active")
	grantPermission(t, f.h, f.tenant, unrelated, "own", "request:read")
	if _, _, err := f.svc.Get(ctx, f.h.Pool, f.tenant, unrelated, instance.ID); !errors.Is(err, reqdomain.ErrForbidden) {
		t.Fatalf("unrelated read: %v", err)
	}
}
