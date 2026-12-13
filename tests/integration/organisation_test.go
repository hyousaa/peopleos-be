package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	orgpostgres "github.com/hyousaa/peopleos-be/internal/modules/organization/adapter/postgres"
	orgdomain "github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
	orgusecase "github.com/hyousaa/peopleos-be/internal/modules/organization/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

func newOrganisationFixture(t *testing.T) (*Harness, *orgusecase.Service, uuid.UUID, uuid.UUID) {
	t.Helper()
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenant := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "org tenant"); err != nil {
		t.Fatal(err)
	}
	actor := uuid.New()
	svc := orgusecase.NewService(orgpostgres.NewRepository(), auditpostgres.NewWriter(clock.Real{}), database.NewTransactor(h.Pool))
	return h, svc, tenant, actor
}

func createOrgEmployee(t *testing.T, h *Harness, tenant, department, position uuid.UUID, number string) uuid.UUID {
	t.Helper()
	employee := uuid.New()
	_, err := h.Pool.Exec(context.Background(), `
		INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, status, hired_on)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', current_date)
	`, employee, tenant, number, number+"@example.test", "Employee "+number, department, position)
	if err != nil {
		t.Fatal(err)
	}
	return employee
}

func TestDepartmentAndPositionUniqueness(t *testing.T) {
	h, svc, tenant, actor := newOrganisationFixture(t)
	ctx := context.Background()

	department, err := svc.CreateDepartment(ctx, tenant, "Engineering", nil, actor, "req", net.IPv4(127, 0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDepartment(ctx, tenant, "engineering", nil, actor, "req", nil); !errors.Is(err, orgdomain.ErrDepartmentExists) {
		t.Fatalf("duplicate department: %v", err)
	}

	position, err := svc.CreatePosition(ctx, tenant, "Engineer", actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePosition(ctx, tenant, "ENGINEER", actor, "req", nil); !errors.Is(err, orgdomain.ErrPositionExists) {
		t.Fatalf("duplicate position: %v", err)
	}

	departments, err := svc.ListDepartments(ctx, h.Pool, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(departments) != 1 || departments[0].ID != department.ID {
		t.Fatalf("departments = %+v", departments)
	}
	positions, err := svc.ListPositions(ctx, h.Pool, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].ID != position.ID {
		t.Fatalf("positions = %+v", positions)
	}
}

func TestOrganisationTreeKeepsDepth(t *testing.T) {
	h, svc, tenant, actor := newOrganisationFixture(t)
	ctx := context.Background()

	root, err := svc.CreateDepartment(ctx, tenant, "Company", nil, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreateDepartment(ctx, tenant, "Engineering", &root.ID, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := svc.CreateDepartment(ctx, tenant, "Platform", &child.ID, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}

	tree, err := svc.Tree(ctx, h.Pool, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Departments) != 3 {
		t.Fatalf("departments = %d", len(tree.Departments))
	}
	parents := map[uuid.UUID]*uuid.UUID{}
	for _, department := range tree.Departments {
		parents[department.ID] = department.ParentID
	}
	if parents[grandchild.ID] == nil || *parents[grandchild.ID] != child.ID {
		t.Fatalf("grandchild parent = %v", parents[grandchild.ID])
	}
	if *parents[grandchild.ID] == root.ID {
		t.Fatal("depth collapsed")
	}
}

func TestManagerAssignmentWritesBeforeAndAfterAudit(t *testing.T) {
	h, svc, tenant, actor := newOrganisationFixture(t)
	ctx := context.Background()

	department, err := svc.CreateDepartment(ctx, tenant, "Engineering", nil, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	position, err := svc.CreatePosition(ctx, tenant, "Engineer", actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	employee := createOrgEmployee(t, h, tenant, department.ID, position.ID, "E-001")

	updated, err := svc.UpdateDepartment(ctx, tenant, department.ID,
		orgusecase.DepartmentUpdate{ManagerEmployeeID: &employee}, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ManagerEmployeeID == nil || *updated.ManagerEmployeeID != employee {
		t.Fatalf("manager = %v", updated.ManagerEmployeeID)
	}

	var before, after []byte
	err = h.Pool.QueryRow(ctx, `
		SELECT before_value, after_value FROM audit_logs
		WHERE tenant_id = $1 AND action = 'department.manager_assigned'
		ORDER BY occurred_at DESC LIMIT 1
	`, tenant).Scan(&before, &after)
	if err != nil {
		t.Fatal(err)
	}
	var beforeValue, afterValue map[string]any
	if err := json.Unmarshal(before, &beforeValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, &afterValue); err != nil {
		t.Fatal(err)
	}
	if beforeValue["manager_employee_id"] != nil {
		t.Fatalf("before = %v", beforeValue)
	}
	if afterValue["manager_employee_id"] != employee.String() {
		t.Fatalf("after = %v", afterValue)
	}
}

func TestDepartmentAndPositionDeleteBlockedWhenReferenced(t *testing.T) {
	h, svc, tenant, actor := newOrganisationFixture(t)
	ctx := context.Background()

	department, err := svc.CreateDepartment(ctx, tenant, "Engineering", nil, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	position, err := svc.CreatePosition(ctx, tenant, "Engineer", actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	createOrgEmployee(t, h, tenant, department.ID, position.ID, "E-002")

	if err := svc.DeleteDepartment(ctx, tenant, department.ID, actor, "req", nil); !errors.Is(err, orgdomain.ErrDepartmentInUse) {
		t.Fatalf("department delete: %v", err)
	}
	if err := svc.DeletePosition(ctx, tenant, position.ID, actor, "req", nil); !errors.Is(err, orgdomain.ErrPositionInUse) {
		t.Fatalf("position delete: %v", err)
	}
}

func TestOrganisationIsTenantScoped(t *testing.T) {
	h, svc, tenant, actor := newOrganisationFixture(t)
	ctx := context.Background()

	department, err := svc.CreateDepartment(ctx, tenant, "Engineering", nil, actor, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	other := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, other, "other tenant"); err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListDepartments(ctx, h.Pool, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("other tenant sees %d departments", len(list))
	}
	if _, err := svc.UpdateDepartment(ctx, other, department.ID,
		orgusecase.DepartmentUpdate{Name: stringPtr("Hijacked")}, actor, "req", nil); !errors.Is(err, orgdomain.ErrDepartmentNotFound) {
		t.Fatalf("cross-tenant update: %v", err)
	}
}

func stringPtr(value string) *string { return &value }
