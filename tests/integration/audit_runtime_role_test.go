package integration

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

const runtimeAppDBURL = "postgres://peopleos_app:peopleos_dev@localhost:5432/peopleos_test?sslmode=disable"

func TestComposeRuntimeUsesRestrictedRole(t *testing.T) {
	cases := map[string]string{
		"../../docker-compose.yml":      "DATABASE_URL: postgres://peopleos_app:peopleos_dev@db:5432/peopleos?sslmode=disable",
		"../../docker-compose.demo.yml": "DATABASE_URL: postgres://peopleos_app:peopleos_dev@db:5432/peopleos?sslmode=disable",
		"../../.env.example":            "DATABASE_URL=postgres://peopleos_app:peopleos_dev@localhost:5432/peopleos?sslmode=disable",
		"../../scripts/demo.sh":         "postgres://peopleos_app:peopleos_dev@localhost:5432/peopleos?sslmode=disable",
	}
	for path, want := range cases {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), want) {
			t.Errorf("%s: api must connect as peopleos_app", path)
		}
	}
}

func TestRuntimeRoleCannotMutateAuditLogs(t *testing.T) {
	h := New(t)
	ctx := context.Background()
	pool, err := database.Open(ctx, runtimeAppDBURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var canInsert, canUpdate, canDelete bool
	err = pool.QueryRow(ctx, `
		SELECT has_table_privilege(current_user, 'audit_logs', 'INSERT'),
		       has_table_privilege(current_user, 'audit_logs', 'UPDATE'),
		       has_table_privilege(current_user, 'audit_logs', 'DELETE')
	`).Scan(&canInsert, &canUpdate, &canDelete)
	if err != nil {
		t.Fatal(err)
	}
	if !canInsert || canUpdate || canDelete {
		t.Fatalf("audit privileges = insert:%t update:%t delete:%t", canInsert, canUpdate, canDelete)
	}

	tenant := uuid.New()
	if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "runtime role tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_logs (id, tenant_id, action, entity_type) VALUES ($1, $2, 'role.test', 'test')
	`, uuid.New(), tenant); err != nil {
		t.Fatalf("runtime role must be able to insert audit rows: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET after_value = '{}'::jsonb WHERE tenant_id = $1`, tenant); err == nil {
		t.Fatal("runtime role must not be able to update audit rows")
	}
	if _, err := h.Pool.Exec(ctx, `DELETE FROM audit_logs WHERE tenant_id = $1`, tenant); err != nil {
		t.Fatal(err)
	}
}
