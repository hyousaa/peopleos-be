package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	wfpostgres "github.com/hyousaa/peopleos-be/internal/modules/workflow/adapter/postgres"
	wfdomain "github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
	wfusecase "github.com/hyousaa/peopleos-be/internal/modules/workflow/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type workflowFixture struct {
	svc    *wfusecase.Service
	h      *Harness
	tenant uuid.UUID
	actor  uuid.UUID
}

func newWorkflowFixture(t *testing.T) *workflowFixture {
	t.Helper()
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenant := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "workflow tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, scope, is_active, is_system)
		VALUES ($1, $2, 'HR Administrator', 'tenant', true, false)`, uuid.New(), tenant); err != nil {
		t.Fatal(err)
	}
	actor := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO users (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'hash')`,
		actor, tenant, actor.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	svc := wfusecase.NewService(wfpostgres.NewRepository(), auditpostgres.NewWriter(clock.Real{}), database.NewTransactor(h.Pool))
	return &workflowFixture{svc: svc, h: h, tenant: tenant, actor: actor}
}

func TestWorkflowConfigureCreatesVersions(t *testing.T) {
	f := newWorkflowFixture(t)
	ctx := context.Background()

	v1, err := f.svc.Configure(ctx, f.tenant, f.actor, "Employee change", []string{"manager", "role:HR Administrator"}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v1.Number != 1 || v1.IsActive || len(v1.Steps) != 2 {
		t.Fatalf("v1 = %+v", v1)
	}
	v2, err := f.svc.Configure(ctx, f.tenant, f.actor, "employee change", []string{"manager"}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v2.Number != 2 || v2.DefinitionID != v1.DefinitionID {
		t.Fatalf("v2 = %+v", v2)
	}

	definitions, err := f.svc.List(ctx, f.h.Pool, f.tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 1 || len(definitions[0].Versions) != 2 {
		t.Fatalf("definitions = %+v", definitions)
	}
	if len(definitions[0].Versions[0].Steps) != 2 || len(definitions[0].Versions[1].Steps) != 1 {
		t.Fatalf("steps = %+v", definitions[0].Versions)
	}

	var auditRows int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action IN ('workflow.definition_created', 'workflow.version_created')`).Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if auditRows != 3 {
		t.Fatalf("audit rows = %d", auditRows)
	}
}

func TestWorkflowRejectsUnresolvableRules(t *testing.T) {
	f := newWorkflowFixture(t)
	ctx := context.Background()

	if _, err := f.svc.Configure(ctx, f.tenant, f.actor, "Bad", []string{"ceo"}, "req", nil); !errors.Is(err, wfdomain.ErrRuleInvalid) {
		t.Fatalf("malformed rule: %v", err)
	}
	if _, err := f.svc.Configure(ctx, f.tenant, f.actor, "Bad", []string{"role:Missing Role"}, "req", nil); !errors.Is(err, wfdomain.ErrRuleUnresolvable) {
		t.Fatalf("missing role: %v", err)
	}
	if _, err := f.svc.Configure(ctx, f.tenant, f.actor, "Bad", []string{"user:" + uuid.NewString()}, "req", nil); !errors.Is(err, wfdomain.ErrRuleUnresolvable) {
		t.Fatalf("missing user: %v", err)
	}
	if _, err := f.svc.Configure(ctx, f.tenant, f.actor, "Bad", nil, "req", nil); !errors.Is(err, wfdomain.ErrNoSteps) {
		t.Fatalf("no steps: %v", err)
	}
	definitions, err := f.svc.List(ctx, f.h.Pool, f.tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 0 {
		t.Fatalf("rejected configuration was stored: %+v", definitions)
	}
}

func TestWorkflowActivationKeepsOneActiveVersion(t *testing.T) {
	f := newWorkflowFixture(t)
	ctx := context.Background()

	v1, err := f.svc.Configure(ctx, f.tenant, f.actor, "Leave", []string{"manager"}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Configure(ctx, f.tenant, f.actor, "Leave", []string{"manager", "role:HR Administrator"}, "req", nil); err != nil {
		t.Fatal(err)
	}
	active, err := f.svc.Activate(ctx, f.tenant, f.actor, v1.DefinitionID, 2, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !active.IsActive || active.Number != 2 {
		t.Fatalf("active = %+v", active)
	}

	var activeCount int
	if err := f.h.Pool.QueryRow(ctx, `SELECT count(*) FROM workflow_versions WHERE definition_id = $1 AND is_active`, v1.DefinitionID).Scan(&activeCount); err != nil {
		t.Fatal(err)
	}
	if activeCount != 1 {
		t.Fatalf("active versions = %d", activeCount)
	}

	definitions, err := f.svc.List(ctx, f.h.Pool, f.tenant)
	if err != nil {
		t.Fatal(err)
	}
	versions := definitions[0].Versions
	if versions[0].IsActive || !versions[1].IsActive {
		t.Fatalf("versions = %+v", versions)
	}
	if len(versions[0].Steps) != 1 || versions[0].Steps[0].Rule != "manager" {
		t.Fatalf("version 1 was mutated: %+v", versions[0])
	}
}

func TestWorkflowIsTenantScoped(t *testing.T) {
	f := newWorkflowFixture(t)
	ctx := context.Background()
	v1, err := f.svc.Configure(ctx, f.tenant, f.actor, "Scoped", []string{"manager"}, "req", nil)
	if err != nil {
		t.Fatal(err)
	}
	other := uuid.New()
	if _, err := f.h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, other, "other"); err != nil {
		t.Fatal(err)
	}
	definitions, err := f.svc.List(ctx, f.h.Pool, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 0 {
		t.Fatalf("other tenant sees %+v", definitions)
	}
	if _, err := f.svc.Activate(ctx, other, f.actor, v1.DefinitionID, 1, "req", nil); !errors.Is(err, wfdomain.ErrVersionNotFound) {
		t.Fatalf("cross-tenant activation: %v", err)
	}
}
