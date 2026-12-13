package usecase

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type fakeRepo struct {
	departments map[uuid.UUID]domain.Department
	positions   map[uuid.UUID]domain.Position
	employees   map[uuid.UUID]uuid.UUID
	createErr   error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		departments: map[uuid.UUID]domain.Department{},
		positions:   map[uuid.UUID]domain.Position{},
		employees:   map[uuid.UUID]uuid.UUID{},
	}
}

func (r *fakeRepo) ListDepartments(_ context.Context, _ database.Querier, tenantID uuid.UUID) ([]domain.Department, error) {
	var result []domain.Department
	for _, department := range r.departments {
		if department.TenantID == tenantID {
			result = append(result, department)
		}
	}
	return result, nil
}

func (r *fakeRepo) GetDepartment(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) (domain.Department, error) {
	department, ok := r.departments[id]
	if !ok || department.TenantID != tenantID {
		return domain.Department{}, domain.ErrDepartmentNotFound
	}
	return department, nil
}

func (r *fakeRepo) CreateDepartment(_ context.Context, _ database.Querier, department domain.Department) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.departments[department.ID] = department
	return nil
}

func (r *fakeRepo) RenameDepartment(_ context.Context, _ database.Querier, tenantID, id uuid.UUID, name string) error {
	department := r.departments[id]
	department.Name = name
	r.departments[id] = department
	return nil
}

func (r *fakeRepo) SetDepartmentParent(_ context.Context, _ database.Querier, tenantID, id uuid.UUID, parentID *uuid.UUID) error {
	department := r.departments[id]
	department.ParentID = parentID
	r.departments[id] = department
	return nil
}

func (r *fakeRepo) SetDepartmentManager(_ context.Context, _ database.Querier, tenantID, id uuid.UUID, managerID *uuid.UUID) error {
	department := r.departments[id]
	department.ManagerEmployeeID = managerID
	r.departments[id] = department
	return nil
}

func (r *fakeRepo) SoftDeleteDepartment(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) error {
	delete(r.departments, id)
	return nil
}

func (r *fakeRepo) CountActiveEmployeesInDepartment(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) (int, error) {
	count := 0
	for _, departmentID := range r.employees {
		if departmentID == id {
			count++
		}
	}
	return count, nil
}

func (r *fakeRepo) CountChildDepartments(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) (int, error) {
	count := 0
	for _, department := range r.departments {
		if department.ParentID != nil && *department.ParentID == id {
			count++
		}
	}
	return count, nil
}

func (r *fakeRepo) ListPositions(_ context.Context, _ database.Querier, tenantID uuid.UUID) ([]domain.Position, error) {
	var result []domain.Position
	for _, position := range r.positions {
		if position.TenantID == tenantID {
			result = append(result, position)
		}
	}
	return result, nil
}

func (r *fakeRepo) GetPosition(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) (domain.Position, error) {
	position, ok := r.positions[id]
	if !ok || position.TenantID != tenantID {
		return domain.Position{}, domain.ErrPositionNotFound
	}
	return position, nil
}

func (r *fakeRepo) CreatePosition(_ context.Context, _ database.Querier, position domain.Position) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.positions[position.ID] = position
	return nil
}

func (r *fakeRepo) RenamePosition(_ context.Context, _ database.Querier, tenantID, id uuid.UUID, title string) error {
	position := r.positions[id]
	position.Title = title
	r.positions[id] = position
	return nil
}

func (r *fakeRepo) SoftDeletePosition(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) error {
	delete(r.positions, id)
	return nil
}

func (r *fakeRepo) CountEmployeesInPosition(_ context.Context, _ database.Querier, tenantID, id uuid.UUID) (int, error) {
	count := 0
	for _, positionID := range r.employees {
		if positionID == id {
			count++
		}
	}
	return count, nil
}

func (r *fakeRepo) EmployeeExists(_ context.Context, _ database.Querier, tenantID, employeeID uuid.UUID) (bool, error) {
	_, ok := r.employees[employeeID]
	return ok, nil
}

type fakeTx struct{}

func (fakeTx) WithinTx(_ context.Context, fn func(database.Querier) error) error { return fn(nil) }

type fakeAuditor struct{ events []auditdomain.Event }

func (a *fakeAuditor) Write(_ context.Context, _ database.Querier, event auditdomain.Event) error {
	a.events = append(a.events, event)
	return nil
}

func newFixture() (*Service, *fakeRepo, *fakeAuditor) {
	repo := newFakeRepo()
	auditor := &fakeAuditor{}
	return NewService(repo, auditor, fakeTx{}), repo, auditor
}

func TestUpdateDepartmentRejectsCycle(t *testing.T) {
	svc, repo, _ := newFixture()
	tenant := uuid.New()
	parent := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Engineering"}
	child := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Platform", ParentID: &parent.ID}
	repo.departments[parent.ID] = parent
	repo.departments[child.ID] = child

	_, err := svc.UpdateDepartment(context.Background(), tenant, parent.ID,
		DepartmentUpdate{ParentID: &child.ID}, uuid.New(), "req", net.IPv4(127, 0, 0, 1))
	if !errors.Is(err, domain.ErrDepartmentCycle) {
		t.Fatalf("err = %v", err)
	}
}

func TestUpdateDepartmentRejectsSelfParent(t *testing.T) {
	svc, repo, _ := newFixture()
	tenant := uuid.New()
	department := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Engineering"}
	repo.departments[department.ID] = department

	_, err := svc.UpdateDepartment(context.Background(), tenant, department.ID,
		DepartmentUpdate{ParentID: &department.ID}, uuid.New(), "req", nil)
	if !errors.Is(err, domain.ErrDepartmentCycle) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeleteDepartmentBlockedByEmployeesAndChildren(t *testing.T) {
	svc, repo, _ := newFixture()
	tenant := uuid.New()
	department := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Engineering"}
	repo.departments[department.ID] = department
	employee := uuid.New()
	repo.employees[employee] = department.ID

	if err := svc.DeleteDepartment(context.Background(), tenant, department.ID, uuid.New(), "req", nil); !errors.Is(err, domain.ErrDepartmentInUse) {
		t.Fatalf("employee case: %v", err)
	}

	delete(repo.employees, employee)
	child := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Platform", ParentID: &department.ID}
	repo.departments[child.ID] = child
	if err := svc.DeleteDepartment(context.Background(), tenant, department.ID, uuid.New(), "req", nil); !errors.Is(err, domain.ErrDepartmentInUse) {
		t.Fatalf("child case: %v", err)
	}
}

func TestManagerAssignmentAuditsPreviousAndNewValue(t *testing.T) {
	svc, repo, auditor := newFixture()
	tenant := uuid.New()
	department := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Engineering"}
	repo.departments[department.ID] = department
	employee := uuid.New()
	repo.employees[employee] = uuid.New()

	_, err := svc.UpdateDepartment(context.Background(), tenant, department.ID,
		DepartmentUpdate{ManagerEmployeeID: &employee}, uuid.New(), "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != "department.manager_assigned" {
		t.Fatalf("events = %+v", auditor.events)
	}
	before, ok := auditor.events[0].Before.(map[string]any)
	if !ok || before["manager_employee_id"] != (*uuid.UUID)(nil) {
		t.Fatalf("before = %#v", auditor.events[0].Before)
	}
	after, ok := auditor.events[0].After.(map[string]any)
	afterID, isUUID := after["manager_employee_id"].(*uuid.UUID)
	if !ok || !isUUID || afterID == nil || *afterID != employee {
		t.Fatalf("after = %#v", auditor.events[0].After)
	}
}

func TestUpdateDepartmentRejectsUnknownManager(t *testing.T) {
	svc, repo, _ := newFixture()
	tenant := uuid.New()
	department := domain.Department{ID: uuid.New(), TenantID: tenant, Name: "Engineering"}
	repo.departments[department.ID] = department
	unknown := uuid.New()

	_, err := svc.UpdateDepartment(context.Background(), tenant, department.ID,
		DepartmentUpdate{ManagerEmployeeID: &unknown}, uuid.New(), "req", nil)
	if !errors.Is(err, domain.ErrEmployeeNotFound) {
		t.Fatalf("err = %v", err)
	}
}
