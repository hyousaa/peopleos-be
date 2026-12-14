package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/password"
)

var acmeID = uuid.MustParse("11111111-1111-4111-8111-111111111111")
var globexID = uuid.MustParse("22222222-2222-4222-8222-222222222222")

var seededRoles = []struct {
	name  string
	scope string
}{
	{"System Administrator", "tenant"},
	{"HR Administrator", "tenant"},
	{"Department Manager", "department"},
	{"Employee", "own"},
	{"Internal Auditor", "tenant"},
}

var seededUsers = []struct {
	local string
	role  string
}{
	{"admin", "System Administrator"},
	{"manager", "Department Manager"},
	{"employee", "Employee"},
}

func main() {
	secret := os.Getenv("SEED_PASSWORD")
	if secret == "" {
		log.Fatal("SEED_PASSWORD is required")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	hash, err := password.Hash(secret)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return seed(ctx, tx, hash)
	}); err != nil {
		log.Fatal(err)
	}
}

func seed(ctx context.Context, tx pgx.Tx, hash string) error {
	for _, tenant := range []struct {
		id   uuid.UUID
		name string
		slug string
		host string
	}{{acmeID, "Acme", "acme", "acme.test"}, {globexID, "Globex", "globex", "globex.test"}} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO tenants (id, name, slug) VALUES ($1, $2, $3)
			ON CONFLICT (id) DO UPDATE SET slug = EXCLUDED.slug
		`, tenant.id, tenant.name, tenant.slug); err != nil {
			return err
		}

		for _, role := range seededRoles {
			roleID := deterministicID(tenant.id, "role:"+role.name)
			if _, err := tx.Exec(ctx, `
				INSERT INTO roles (id, tenant_id, name, scope, is_system)
				VALUES ($1, $2, $3, $4::permission_scope, true)
				ON CONFLICT (id) DO UPDATE SET scope = EXCLUDED.scope, is_active = true, is_system = true
			`, roleID, tenant.id, role.name, role.scope); err != nil {
				return err
			}
		}

		adminID := deterministicID(tenant.id, "role:System Administrator")
		if _, err := tx.Exec(ctx, `
			INSERT INTO role_permissions (tenant_id, role_id, permission_id)
			SELECT $1, $2, p.id FROM permissions p
			ON CONFLICT DO NOTHING
		`, tenant.id, adminID); err != nil {
			return err
		}

		for _, user := range seededUsers {
			userID := deterministicID(tenant.id, "user:"+user.local)
			email := fmt.Sprintf("%s@%s", user.local, tenant.host)
			if _, err := tx.Exec(ctx, `
				INSERT INTO users (id, tenant_id, email, password_hash)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (tenant_id, lower(email)) DO UPDATE SET password_hash = EXCLUDED.password_hash, state = 'active'
			`, userID, tenant.id, email, hash); err != nil {
				return err
			}
			roleID := deterministicID(tenant.id, "role:"+user.role)
			if _, err := tx.Exec(ctx, `
				INSERT INTO user_roles (tenant_id, user_id, role_id)
				VALUES ($1, $2, $3)
				ON CONFLICT DO NOTHING
			`, tenant.id, userID, roleID); err != nil {
				return err
			}
		}

		for _, leaveType := range []struct {
			key   string
			name  string
			days  float64
		}{
			{"annual", "Annual", 20},
			{"sick", "Sick", 10},
		} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO leave_types (id, tenant_id, name, annual_days)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, annual_days = EXCLUDED.annual_days, deleted_at = NULL
			`, deterministicID(tenant.id, "leave-type:"+leaveType.key), tenant.id, leaveType.name, leaveType.days); err != nil {
				return err
			}
		}

		definitionID := deterministicID(tenant.id, "workflow:Leave")
		if _, err := tx.Exec(ctx, `
			INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, 'Leave')
			ON CONFLICT (id) DO NOTHING
		`, definitionID, tenant.id); err != nil {
			return err
		}
		versionID := deterministicID(tenant.id, "workflow:Leave:v1")
		if _, err := tx.Exec(ctx, `
			INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active)
			VALUES ($1, $2, $3, 1, true)
			ON CONFLICT (id) DO NOTHING
		`, versionID, tenant.id, definitionID); err != nil {
			return err
		}
		for order, rule := range []string{"manager", "role:HR Administrator"} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (version_id, step_order) DO NOTHING
			`, deterministicID(tenant.id, fmt.Sprintf("workflow:Leave:step:%d", order+1)), tenant.id, versionID, order+1, rule); err != nil {
				return err
			}
		}
	}
	return nil
}

func deterministicID(tenantID uuid.UUID, key string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID.String()+":"+key))
}
