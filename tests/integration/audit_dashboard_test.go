package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	auditusecase "github.com/hyousaa/peopleos-be/internal/modules/audit/usecase"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	dashpostgres "github.com/hyousaa/peopleos-be/internal/modules/dashboard/adapter/postgres"
	dashdomain "github.com/hyousaa/peopleos-be/internal/modules/dashboard/domain"
	dashusecase "github.com/hyousaa/peopleos-be/internal/modules/dashboard/usecase"
	reqpostgres "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/postgres"
	requsecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type readFixture struct {
	h          *Harness
	tenant     uuid.UUID
	dept       uuid.UUID
	position   uuid.UUID
	manager    uuid.UUID
	requester  uuid.UUID
	requesterE uuid.UUID
}

func newReadFixture(t *testing.T) *readFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "read tenant")
	dept := uuid.New()
	mustExec(t, h, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering")
	position := uuid.New()
	mustExec(t, h, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer")
	manager := newUser(t, h, tenant, "tenant")
	managerE := newEmployee(t, h, tenant, dept, position, "E-MGR", &manager, nil, "active")
	requester := newUser(t, h, tenant, "own")
	requesterE := newEmployee(t, h, tenant, dept, position, "E-REQ", &requester, &managerE, "active")
	return &readFixture{h: h, tenant: tenant, dept: dept, position: position, manager: manager, requester: requester, requesterE: requesterE}
}

func TestAuditReadRequiresTenantScope(t *testing.T) {
	f := newReadFixture(t)
	ctx := context.Background()
	writer := auditpostgres.NewWriter(clock.Real{})
	entity := uuid.New()
	if err := writer.Write(ctx, f.h.Pool, auditdomain.Event{
		TenantID: f.tenant, Action: "employee.created", EntityType: "employee", EntityID: &entity,
		After: map[string]any{"full_name": "Test"},
	}); err != nil {
		t.Fatal(err)
	}

	auditor := newUser(t, f.h, f.tenant, "tenant")
	grantPermission(t, f.h, f.tenant, auditor, "tenant", "audit:read")
	narrow := newUser(t, f.h, f.tenant, "own")
	grantPermission(t, f.h, f.tenant, narrow, "own", "audit:read")

	reader := auditusecase.NewReader(auditpostgres.NewReader(), authpostgres.NewScopeReader(f.h.Pool))
	events, total, err := reader.List(ctx, f.h.Pool, f.tenant, auditor, auditport.Filter{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(events) != 1 || events[0].Action != "employee.created" {
		t.Fatalf("events = %+v total = %d", events, total)
	}
	if _, _, err := reader.List(ctx, f.h.Pool, f.tenant, narrow, auditport.Filter{Page: 1, PerPage: 20}); !errors.Is(err, auditport.ErrForbidden) {
		t.Fatalf("narrow scope: %v", err)
	}

	other := uuid.New()
	mustExec(t, f.h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, other, "other")
	auditor2 := newUser(t, f.h, other, "tenant")
	grantPermission(t, f.h, other, auditor2, "tenant", "audit:read")
	events, _, err = reader.List(ctx, f.h.Pool, other, auditor2, auditport.Filter{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("cross-tenant events = %+v", events)
	}
}

func TestDashboardSummary(t *testing.T) {
	f := newReadFixture(t)
	ctx := context.Background()
	definition := newWorkflow(t, f.h, f.tenant, "Onboarding", "manager")
	requests := requsecase.NewService(reqpostgres.NewRepository(), authpostgres.NewScopeReader(f.h.Pool), auditpostgres.NewWriter(clock.Real{}), database.NewTransactor(f.h.Pool))
	if _, err := requests.Submit(ctx, f.tenant, f.requester, requsecase.SubmitInput{
		DefinitionID: definition, RequestType: "onboarding", Payload: []byte(`{}`),
	}, "req", nil); err != nil {
		t.Fatal(err)
	}

	dashboard := dashusecase.NewService(dashpostgres.NewRepository(), authpostgres.NewPermissionChecker(f.h.Pool), authpostgres.NewScopeReader(f.h.Pool))

	hr := newUser(t, f.h, f.tenant, "tenant")
	grantPermission(t, f.h, f.tenant, hr, "tenant", "dashboard:read", "employee:read", "request:read", "approval:decide")
	summary, err := dashboard.Summary(ctx, f.h.Pool, f.tenant, hr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Headcount == nil || *summary.Headcount != 2 {
		t.Fatalf("headcount = %v", summary.Headcount)
	}
	if summary.RequestsByStatus["in_review"] != 1 {
		t.Fatalf("counts = %+v", summary.RequestsByStatus)
	}

	filtered, err := dashboard.Summary(ctx, f.h.Pool, f.tenant, hr, &f.dept)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Headcount == nil || *filtered.Headcount != 2 {
		t.Fatalf("filtered headcount = %v", filtered.Headcount)
	}

	grantPermission(t, f.h, f.tenant, f.manager, "tenant", "approval:decide")
	managerSummary, err := dashboard.Summary(ctx, f.h.Pool, f.tenant, f.manager, nil)
	if err != nil {
		t.Fatal(err)
	}
	if managerSummary.PendingApprovals == nil || *managerSummary.PendingApprovals != 1 {
		t.Fatalf("pending = %v", managerSummary.PendingApprovals)
	}

	nobody := newUser(t, f.h, f.tenant, "own")
	if _, err := dashboard.Summary(ctx, f.h.Pool, f.tenant, nobody, nil); !errors.Is(err, dashdomain.ErrForbidden) {
		t.Fatalf("no permission: %v", err)
	}
}
