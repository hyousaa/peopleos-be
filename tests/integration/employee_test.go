package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	emppostgres "github.com/hyousaa/peopleos-be/internal/modules/employee/adapter/postgres"
	empdomain "github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	empusecase "github.com/hyousaa/peopleos-be/internal/modules/employee/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type employeeFixture struct {
	h        *Harness
	svc      *empusecase.Service
	tenant   uuid.UUID
	actor    uuid.UUID
	dept     uuid.UUID
	position uuid.UUID
}

func newEmployeeFixture(t *testing.T) *employeeFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenant := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "employee tenant"); err != nil {
		t.Fatal(err)
	}
	dept := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering"); err != nil {
		t.Fatal(err)
	}
	position := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer"); err != nil {
		t.Fatal(err)
	}
	actor := newUser(t, h, tenant, "tenant")
	svc := empusecase.NewService(emppostgres.NewRepository(), authpostgres.NewScopeReader(h.Pool), auditpostgres.NewWriter(clock.Real{}), database.NewTransactor(h.Pool), nil)
	return &employeeFixture{h: h, svc: svc, tenant: tenant, actor: actor, dept: dept, position: position}
}

func newUser(t *testing.T, h *Harness, tenant uuid.UUID, scope string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	user := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, $4)`,
		user, tenant, user.String()+"@example.test", "hash"); err != nil {
		t.Fatal(err)
	}
	role := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, scope, is_active, is_system) VALUES ($1, $2, $3, $4::permission_scope, true, false)`,
		role, tenant, "role-"+role.String(), scope); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `
		INSERT INTO role_permissions (tenant_id, role_id, permission_id)
		SELECT $1, $2, p.id FROM permissions p WHERE p.resource || ':' || p.action IN ('employee:read', 'employee:create')
	`, tenant, role); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenant, user, role); err != nil {
		t.Fatal(err)
	}
	return user
}

func (f *employeeFixture) create(t *testing.T, number string, userID *uuid.UUID) empdomain.Employee {
	t.Helper()
	employee, err := f.svc.Create(context.Background(), f.tenant, f.actor, empusecase.CreateInput{
		Number:       number,
		WorkEmail:    number + "@example.test",
		FullName:     "Employee " + number,
		DepartmentID: f.dept,
		PositionID:   f.position,
		UserID:       userID,
		HiredOn:      "2026-01-05",
	}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	return employee
}

func TestEmployeeCreateWritesAuditAndHistory(t *testing.T) {
	f := newEmployeeFixture(t)
	ctx := context.Background()
	employee := f.create(t, "E-001", nil)

	var auditRows int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE entity_type = 'employee' AND entity_id = $1`, employee.ID).Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if auditRows != 1 {
		t.Fatalf("audit rows = %d", auditRows)
	}
	var historyRows int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM employment_histories WHERE employee_id = $1`, employee.ID).Scan(&historyRows); err != nil {
		t.Fatal(err)
	}
	if historyRows != 1 {
		t.Fatalf("employment history rows = %d", historyRows)
	}

	entries, err := f.svc.History(ctx, f.h.Pool, f.tenant, f.actor, employee.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Action != "employee.created" {
		t.Fatalf("history = %+v", entries)
	}
	if entries[0].ActorUserID == nil || *entries[0].ActorUserID != f.actor {
		t.Fatalf("actor = %v", entries[0].ActorUserID)
	}
}

func TestEmployeeUniquenessAndTenantReferences(t *testing.T) {
	f := newEmployeeFixture(t)
	ctx := context.Background()
	f.create(t, "E-001", nil)

	base := empusecase.CreateInput{Number: "E-001", WorkEmail: "other@example.test", FullName: "Other",
		DepartmentID: f.dept, PositionID: f.position, HiredOn: "2026-01-05"}
	if _, err := f.svc.Create(ctx, f.tenant, f.actor, base, "req", nil); !errors.Is(err, empdomain.ErrEmployeeExists) {
		t.Fatalf("duplicate number: %v", err)
	}

	base.Number, base.WorkEmail = "E-002", "E-001@example.test"
	if _, err := f.svc.Create(ctx, f.tenant, f.actor, base, "req", nil); !errors.Is(err, empdomain.ErrEmployeeExists) {
		t.Fatalf("duplicate email: %v", err)
	}

	other := uuid.New()
	if _, err := f.h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, other, "other"); err != nil {
		t.Fatal(err)
	}
	base.Number, base.WorkEmail, base.DepartmentID = "E-003", "e3@example.test", other
	if _, err := f.svc.Create(ctx, f.tenant, f.actor, base, "req", nil); !errors.Is(err, empdomain.ErrDepartmentNotFound) {
		t.Fatalf("cross-tenant department: %v", err)
	}
}

func TestEmployeeReadScope(t *testing.T) {
	f := newEmployeeFixture(t)
	ctx := context.Background()

	ownUser := newUser(t, f.h, f.tenant, "own")
	ownEmployee := f.create(t, "E-OWN", &ownUser)
	other := f.create(t, "E-OTHER", nil)

	if _, err := f.svc.Get(ctx, f.h.Pool, f.tenant, ownUser, ownEmployee.ID); err != nil {
		t.Fatalf("own read: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.h.Pool, f.tenant, ownUser, other.ID); !errors.Is(err, empdomain.ErrForbidden) {
		t.Fatalf("own read of another: %v", err)
	}
	list, total, err := f.svc.List(ctx, f.h.Pool, f.tenant, ownUser, empdomain.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != ownEmployee.ID {
		t.Fatalf("own list = %d %+v", total, list)
	}

	managerUser := newUser(t, f.h, f.tenant, "department")
	managerEmployee := f.create(t, "E-MGR", &managerUser)
	if _, err := f.h.Pool.Exec(ctx, `UPDATE departments SET manager_employee_id = $1 WHERE id = $2`, managerEmployee.ID, f.dept); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(ctx, f.h.Pool, f.tenant, managerUser, other.ID); err != nil {
		t.Fatalf("managed department read: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.h.Pool, f.tenant, f.actor, other.ID); err != nil {
		t.Fatalf("tenant read: %v", err)
	}
}

func TestEmployeeHistoryIsScoped(t *testing.T) {
	f := newEmployeeFixture(t)
	ctx := context.Background()
	ownUser := newUser(t, f.h, f.tenant, "own")
	f.create(t, "E-OWN", &ownUser)
	other := f.create(t, "E-OTHER", nil)

	if _, err := f.svc.History(ctx, f.h.Pool, f.tenant, ownUser, other.ID); !errors.Is(err, empdomain.ErrForbidden) {
		t.Fatalf("history scope: %v", err)
	}
}
