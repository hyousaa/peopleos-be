package integration

import (
	"context"
	"testing"
)

var dataModelTables = []string{
	"tenants", "users", "sessions", "password_resets",
	"roles", "permissions", "user_roles", "role_permissions",
	"departments", "positions",
	"employees", "employment_histories", "employee_changes",
	"workflow_definitions", "workflow_versions", "workflow_steps",
	"workflow_instances", "approval_tasks", "approval_histories",
	"leave_types", "leave_balances", "leave_transactions",
	"notifications", "audit_logs",
}

var tenantParents = []string{
	"users", "roles", "departments", "positions", "employees",
	"workflow_definitions", "workflow_versions", "workflow_instances",
	"approval_tasks", "leave_types", "leave_balances",
}

func TestFullSchemaContract(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	for _, table := range dataModelTables {
		var exists int
		if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`, table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != 1 {
			t.Fatalf("missing table %s", table)
		}
		if table == "permissions" || table == "tenants" {
			continue
		}
		var nullable string
		if err := h.Pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 AND column_name = 'tenant_id'`, table).Scan(&nullable); err != nil {
			t.Fatal(err)
		}
		if nullable != "NO" {
			t.Fatalf("%s.tenant_id is %s", table, nullable)
		}
	}

	for _, table := range tenantParents {
		var count int
		if err := h.Pool.QueryRow(ctx, `
			SELECT count(*) FROM pg_indexes
			WHERE schemaname = 'public' AND tablename = $1
			  AND indexdef LIKE '%UNIQUE%tenant_id%id%'
		`, table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 0 {
			t.Fatalf("%s is missing UNIQUE (tenant_id, id)", table)
		}
	}
}
