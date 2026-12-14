package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	leavepostgres "github.com/hyousaa/peopleos-be/internal/modules/leave/adapter/postgres"
	leavedomain "github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	leaveusecase "github.com/hyousaa/peopleos-be/internal/modules/leave/usecase"
	reqpostgres "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/postgres"
	reqdomain "github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	requsecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type leaveFixture struct {
	h          *Harness
	leaves     *leaveusecase.Service
	requests   *requsecase.Service
	tenant     uuid.UUID
	requester  uuid.UUID
	requesterE uuid.UUID
	manager    uuid.UUID
	managerE   uuid.UUID
	hr         uuid.UUID
	annual     uuid.UUID
	tiny       uuid.UUID
}

func newLeaveFixture(t *testing.T) *leaveFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "leave tenant")
	dept := uuid.New()
	mustExec(t, h, `INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)`, dept, tenant, "Engineering")
	position := uuid.New()
	mustExec(t, h, `INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)`, position, tenant, "Engineer")

	manager := newUser(t, h, tenant, "tenant")
	managerE := newEmployee(t, h, tenant, dept, position, "E-MGR", &manager, nil, "active")
	requester := newUser(t, h, tenant, "own")
	requesterE := newEmployee(t, h, tenant, dept, position, "E-REQ", &requester, &managerE, "active")
	hr := newUser(t, h, tenant, "tenant")
	hrE := newEmployee(t, h, tenant, dept, position, "E-HR", &hr, nil, "active")

	hrRole := uuid.New()
	mustExec(t, h, `INSERT INTO roles (id, tenant_id, name, scope, is_active, is_system) VALUES ($1, $2, 'HR Administrator', 'tenant', true, false)`, hrRole, tenant)
	mustExec(t, h, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenant, hr, hrRole)
	_ = hrE

	annual := uuid.New()
	mustExec(t, h, `INSERT INTO leave_types (id, tenant_id, name, annual_days) VALUES ($1, $2, 'Annual', 20)`, annual, tenant)
	tiny := uuid.New()
	mustExec(t, h, `INSERT INTO leave_types (id, tenant_id, name, annual_days) VALUES ($1, $2, 'Tiny', 1)`, tiny, tenant)

	definition := uuid.New()
	version := uuid.New()
	mustExec(t, h, `INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, 'Leave')`, definition, tenant)
	mustExec(t, h, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active) VALUES ($1, $2, $3, 1, true)`,
		version, tenant, definition)
	mustExec(t, h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 1, 'manager')`,
		uuid.New(), tenant, version)
	mustExec(t, h, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule) VALUES ($1, $2, $3, 2, 'role:HR Administrator')`,
		uuid.New(), tenant, version)

	auditor := auditpostgres.NewWriter(clock.Real{})
	requests := requsecase.NewService(reqpostgres.NewRepository(), authpostgres.NewScopeReader(h.Pool), auditor, database.NewTransactor(h.Pool))
	leaveRepo := leavepostgres.NewRepository()
	leaves := leaveusecase.NewService(leaveRepo, requests, auditor, database.NewTransactor(h.Pool))
	requests.SetEffect(leaveusecase.NewEffect(leaveRepo, nil))

	return &leaveFixture{
		h: h, leaves: leaves, requests: requests, tenant: tenant,
		requester: requester, requesterE: requesterE, manager: manager, managerE: managerE,
		hr: hr, annual: annual, tiny: tiny,
	}
}

func (f *leaveFixture) submit(t *testing.T, leaveType uuid.UUID, start, end string) reqdomain.Instance {
	t.Helper()
	instance, err := f.leaves.Submit(context.Background(), f.h.Pool, f.tenant, f.requester,
		leavedomain.RequestInput{LeaveTypeID: leaveType, StartDate: start, EndDate: end}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	return instance
}

func (f *leaveFixture) approveAll(t *testing.T, instanceID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	for _, user := range []uuid.UUID{f.manager, f.hr} {
		pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, user)
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range pending {
			if task.InstanceID == instanceID {
				if _, _, err := f.requests.Decide(ctx, f.tenant, user, task.ID, true, "ok", "req", nil); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestLeaveBalancesStartAtZero(t *testing.T) {
	f := newLeaveFixture(t)
	balances, err := f.leaves.Balances(context.Background(), f.h.Pool, f.tenant, f.requester)
	if err != nil {
		t.Fatal(err)
	}
	if len(balances) != 2 {
		t.Fatalf("balances = %+v", balances)
	}
	for _, balance := range balances {
		if balance.Remaining != 0 {
			t.Fatalf("zero balance expected for %s: %v", balance.Name, balance.Remaining)
		}
	}
}

func TestLeaveWorkingDaysAndValidation(t *testing.T) {
	f := newLeaveFixture(t)
	ctx := context.Background()

	if got := leaveusecase.WorkingDays(mustDate(t, "2026-01-05"), mustDate(t, "2026-01-11")); got != 5 {
		t.Fatalf("monday-sunday = %v", got)
	}
	if got := leaveusecase.WorkingDays(mustDate(t, "2026-01-10"), mustDate(t, "2026-01-11")); got != 0 {
		t.Fatalf("weekend = %v", got)
	}
	if _, err := f.leaves.Submit(ctx, f.h.Pool, f.tenant, f.requester,
		leavedomain.RequestInput{LeaveTypeID: f.annual, StartDate: "2026-01-09", EndDate: "2026-01-05"}, "req", nil); !errors.Is(err, leavedomain.ErrInvalidDates) {
		t.Fatalf("inverted dates: %v", err)
	}
	if _, err := f.leaves.Submit(ctx, f.h.Pool, f.tenant, f.requester,
		leavedomain.RequestInput{LeaveTypeID: f.annual, StartDate: "2026-01-10", EndDate: "2026-01-11"}, "req", nil); !errors.Is(err, leavedomain.ErrNonWorkingRange) {
		t.Fatalf("weekend only: %v", err)
	}
	if _, err := f.leaves.Submit(ctx, f.h.Pool, f.tenant, f.requester,
		leavedomain.RequestInput{LeaveTypeID: f.tiny, StartDate: "2026-01-05", EndDate: "2026-01-06"}, "req", nil); !errors.Is(err, leavedomain.ErrInsufficientBalance) {
		t.Fatalf("insufficient: %v", err)
	}
}

func TestLeaveApprovalDebitsOnce(t *testing.T) {
	f := newLeaveFixture(t)
	ctx := context.Background()
	instance := f.submit(t, f.annual, "2026-01-05", "2026-01-09")
	f.approveAll(t, instance.ID)

	remaining, transactions := f.annualBalance(t)
	if remaining != 15 || transactions != 1 {
		t.Fatalf("remaining = %v approval transactions = %d", remaining, transactions)
	}

	pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, f.hr)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range pending {
		if task.InstanceID == instance.ID {
			if _, _, err := f.requests.Decide(ctx, f.tenant, f.hr, task.ID, true, "again", "req", nil); !errors.Is(err, reqdomain.ErrTaskDecided) {
				t.Fatalf("second decision: %v", err)
			}
		}
	}
	remaining, transactions = f.annualBalance(t)
	if remaining != 15 || transactions != 1 {
		t.Fatalf("after repeat: remaining = %v transactions = %d", remaining, transactions)
	}

	var status string
	if err := f.h.Pool.QueryRow(ctx, `SELECT status::text FROM workflow_instances WHERE id = $1`, instance.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "approved" {
		t.Fatalf("status = %q", status)
	}
}

func TestLeaveRejectionNeverDebits(t *testing.T) {
	f := newLeaveFixture(t)
	ctx := context.Background()
	instance := f.submit(t, f.annual, "2026-02-02", "2026-02-03")

	pending, err := f.requests.Pending(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %+v", pending)
	}
	if _, _, err := f.requests.Decide(ctx, f.tenant, f.manager, pending[0].ID, false, "no coverage", "req", nil); err != nil {
		t.Fatal(err)
	}
	remaining, transactions := f.annualBalance(t)
	if remaining != 20 || transactions != 0 {
		t.Fatalf("remaining = %v transactions = %d", remaining, transactions)
	}

	var status string
	if err := f.h.Pool.QueryRow(ctx, `SELECT status::text FROM workflow_instances WHERE id = $1`, instance.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "rejected" {
		t.Fatalf("status = %q", status)
	}
}

func TestApprovedLeaveCannotOverlap(t *testing.T) {
	f := newLeaveFixture(t)
	first := f.submit(t, f.annual, "2026-03-02", "2026-03-06")
	f.approveAll(t, first.ID)

	if _, err := f.leaves.Submit(context.Background(), f.h.Pool, f.tenant, f.requester,
		leavedomain.RequestInput{LeaveTypeID: f.annual, StartDate: "2026-03-05", EndDate: "2026-03-09"}, "req", nil); !errors.Is(err, leavedomain.ErrOverlap) {
		t.Fatalf("overlap: %v", err)
	}
}

func TestCancelApprovedLeaveReverses(t *testing.T) {
	f := newLeaveFixture(t)
	ctx := context.Background()
	instance := f.submit(t, f.annual, "2026-04-06", "2026-04-10")
	f.approveAll(t, instance.ID)

	remaining, _ := f.annualBalance(t)
	if remaining != 15 {
		t.Fatalf("remaining before cancel = %v", remaining)
	}
	item, err := f.leaves.Cancel(ctx, f.h.Pool, f.tenant, f.requester, instance.ID, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "cancelled" {
		t.Fatalf("status = %q", item.Status)
	}
	remaining, _ = f.annualBalance(t)
	if remaining != 20 {
		t.Fatalf("remaining after cancel = %v", remaining)
	}
	var reversals int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM leave_transactions WHERE reason = 'reversal' AND instance_id = $1`, instance.ID).Scan(&reversals); err != nil {
		t.Fatal(err)
	}
	if reversals != 1 {
		t.Fatalf("reversals = %d", reversals)
	}
}

func TestLeaveHistoryIsOwnOnly(t *testing.T) {
	f := newLeaveFixture(t)
	ctx := context.Background()
	instance := f.submit(t, f.annual, "2026-05-04", "2026-05-05")

	items, err := f.leaves.History(ctx, f.h.Pool, f.tenant, f.requester)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].InstanceID != instance.ID || items[0].Days != 2 {
		t.Fatalf("history = %+v", items)
	}
	items, err = f.leaves.History(ctx, f.h.Pool, f.tenant, f.manager)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("manager history = %+v", items)
	}
}

func (f *leaveFixture) annualBalance(t *testing.T) (float64, int) {
	t.Helper()
	ctx := context.Background()
	var remaining float64
	if err := f.h.Pool.QueryRow(ctx, `
		SELECT remaining FROM leave_balances
		WHERE tenant_id = $1 AND employee_id = $2 AND leave_type_id = $3 AND year = 2026
	`, f.tenant, f.requesterE, f.annual).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	var transactions int
	if err := f.h.Pool.QueryRow(ctx, `
		SELECT count(*) FROM leave_transactions WHERE reason = 'approval' AND balance_id IN (
			SELECT id FROM leave_balances WHERE tenant_id = $1 AND employee_id = $2 AND leave_type_id = $3
		)
	`, f.tenant, f.requesterE, f.annual).Scan(&transactions); err != nil {
		t.Fatal(err)
	}
	return remaining, transactions
}

func mustDate(t *testing.T, value string) (parsed time.Time) {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
