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
	empusecase "github.com/hyousaa/peopleos-be/internal/modules/employee/usecase"
	notifpostgres "github.com/hyousaa/peopleos-be/internal/modules/notification/adapter/postgres"
	notifdomain "github.com/hyousaa/peopleos-be/internal/modules/notification/domain"
	notifusecase "github.com/hyousaa/peopleos-be/internal/modules/notification/usecase"
	reqpostgres "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/postgres"
	reqdomain "github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	reqport "github.com/hyousaa/peopleos-be/internal/modules/request/port"
	requsecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type notifFixture struct {
	h          *Harness
	notify     *notifusecase.Service
	requests   *requsecase.Service
	employees  *empusecase.Service
	tenant     uuid.UUID
	dept       uuid.UUID
	position   uuid.UUID
	requester  uuid.UUID
	requesterE uuid.UUID
	manager    uuid.UUID
	managerE   uuid.UUID
	hr         uuid.UUID
	onboarding uuid.UUID
	changeDef  uuid.UUID
}

func newNotifFixture(t *testing.T) *notifFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "notif tenant")
	dept := uuid.New()
	mustExec(t, h, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering")
	position := uuid.New()
	mustExec(t, h, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer")

	manager := newUser(t, h, tenant, "tenant")
	managerE := newEmployee(t, h, tenant, dept, position, "E-MGR", &manager, nil, "active")
	requester := newUser(t, h, tenant, "own")
	requesterE := newEmployee(t, h, tenant, dept, position, "E-REQ", &requester, &managerE, "active")
	hr := newUser(t, h, tenant, "tenant")

	onboarding := newWorkflow(t, h, tenant, "Onboarding", "manager")
	changeDef := newWorkflow(t, h, tenant, "Employee change", "manager")

	auditor := auditpostgres.NewWriter(clock.Real{})
	notify := notifusecase.NewService(notifpostgres.NewRepository())
	requests := requsecase.NewService(reqpostgres.NewRepository(), authpostgres.NewScopeReader(h.Pool), auditor, database.NewTransactor(h.Pool))
	requests.SetNotifier(notify)
	employeeRepo := emppostgres.NewRepository()
	employees := empusecase.NewService(employeeRepo, authpostgres.NewScopeReader(h.Pool), auditor, database.NewTransactor(h.Pool), requests)
	requests.SetEffect(reqport.Effects{empusecase.NewChangeEffect(employeeRepo, auditor, notify)})

	return &notifFixture{
		h: h, notify: notify, requests: requests, employees: employees, tenant: tenant, dept: dept, position: position,
		requester: requester, requesterE: requesterE, manager: manager, managerE: managerE,
		hr: hr, onboarding: onboarding, changeDef: changeDef,
	}
}

func newWorkflow(t *testing.T, h *Harness, tenant uuid.UUID, name, rule string) uuid.UUID {
	t.Helper()
	definition := uuid.New()
	version := uuid.New()
	mustExec(t, h, `INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, $3)`, definition, tenant, name)
	mustExec(t, h, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 1, true)`,
		version, tenant, definition)
	mustExec(t, h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, $4)`,
		uuid.New(), tenant, version, rule)
	return definition
}

func (f *notifFixture) count(t *testing.T, user uuid.UUID, kind string) int {
	t.Helper()
	var count int
	if err := f.h.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM notifications WHERE tenant_id = $1 AND user_id = $2 AND kind = $3`,
		f.tenant, user, kind).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func (f *notifFixture) submit(t *testing.T) reqdomain.Instance {
	t.Helper()
	instance, err := f.requests.Submit(context.Background(), f.tenant, f.requester, requsecase.SubmitInput{
		DefinitionID: f.onboarding, RequestType: "onboarding", Payload: json.RawMessage(`{}`),
	}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	return instance
}

func TestTaskActivationNotifiesApproverOnly(t *testing.T) {
	f := newNotifFixture(t)
	f.submit(t)

	if got := f.count(t, f.manager, "approval_task"); got != 1 {
		t.Fatalf("approver notifications = %d", got)
	}
	if got := f.count(t, f.requester, "approval_task"); got != 0 {
		t.Fatalf("requester task notifications = %d", got)
	}
}

func TestTerminalDecisionNotifiesRequester(t *testing.T) {
	f := newNotifFixture(t)
	ctx := context.Background()
	f.submit(t)

	pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.requests.Decide(ctx, f.tenant, f.manager, pending[0].ID, true, "ok", "req", nil); err != nil {
		t.Fatal(err)
	}
	if got := f.count(t, f.requester, "request_approved"); got != 1 {
		t.Fatalf("requester approvals = %d", got)
	}

	second := f.submit(t)
	pending, err = f.requests.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range pending {
		if task.InstanceID == second.ID {
			if _, _, err := f.requests.Decide(ctx, f.tenant, f.manager, task.ID, false, "no", "req", nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := f.count(t, f.requester, "request_rejected"); got != 1 {
		t.Fatalf("requester rejections = %d", got)
	}
}

func TestMarkReadIsIdempotentAndOwnerOnly(t *testing.T) {
	f := newNotifFixture(t)
	ctx := context.Background()
	f.submit(t)

	items, _, err := f.notify.List(ctx, f.h.Pool, f.tenant, f.manager, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	id := items[0].ID
	if err := f.notify.MarkRead(ctx, f.h.Pool, f.tenant, f.manager, id); err != nil {
		t.Fatal(err)
	}
	if err := f.notify.MarkRead(ctx, f.h.Pool, f.tenant, f.manager, id); err != nil {
		t.Fatalf("second mark read: %v", err)
	}
	items, _, err = f.notify.List(ctx, f.h.Pool, f.tenant, f.manager, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if items[0].ReadAt == nil {
		t.Fatal("read_at not set")
	}
	if err := f.notify.MarkRead(ctx, f.h.Pool, f.tenant, f.requester, id); !errors.Is(err, notifdomain.ErrForbidden) {
		t.Fatalf("other user mark read: %v", err)
	}
}

func TestAppliedEmployeeChangeNotifiesSubscribers(t *testing.T) {
	f := newNotifFixture(t)
	ctx := context.Background()
	value, _ := json.Marshal("Renamed")
	if _, err := f.employees.SubmitChange(ctx, f.h.Pool, f.tenant, f.requester, f.requesterE, "full_name", value, "req", nil); err != nil {
		t.Fatal(err)
	}
	pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.requests.Decide(ctx, f.tenant, f.manager, pending[0].ID, true, "ok", "req", nil); err != nil {
		t.Fatal(err)
	}
	if got := f.count(t, f.hr, "employee_change_applied"); got != 1 {
		t.Fatalf("hr notifications = %d", got)
	}
	if got := f.count(t, f.requester, "employee_change_applied"); got != 0 {
		t.Fatalf("actor notified = %d", got)
	}
}

func TestFailedBusinessChangeWritesNoNotification(t *testing.T) {
	f := newNotifFixture(t)
	ctx := context.Background()
	inactive := newUser(t, f.h, f.tenant, "own")
	newEmployee(t, f.h, f.tenant, f.dept, f.position, "E-OFF", &inactive, nil, "inactive")
	if _, err := f.requests.Submit(ctx, f.tenant, inactive, requsecase.SubmitInput{
		DefinitionID: f.onboarding, RequestType: "onboarding", Payload: json.RawMessage(`{}`),
	}, "req", nil); !errors.Is(err, reqdomain.ErrRequesterInactive) {
		t.Fatalf("inactive submit: %v", err)
	}
	if got := f.count(t, f.manager, "approval_task"); got != 0 {
		t.Fatalf("notifications after rollback = %d", got)
	}
}
