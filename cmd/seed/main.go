package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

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
	{"admin", "HR Administrator"},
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

		roleGrants := map[string][]string{
			"HR Administrator": {
				"employee:read", "employee:create", "employee:update", "employee:change-request",
				"request:read", "request:create", "approval:read", "approval:decide",
				"workflow:read", "workflow:configure", "audit:read", "dashboard:read",
				"organisation:read", "department:read", "position:read",
				"leave:read", "leave:request", "leave-policy:read", "leave-policy:manage",
				"user:read", "role:read",
			},
			"Department Manager": {
				"employee:read", "request:read", "request:create", "approval:read", "approval:decide",
				"dashboard:read", "leave:read", "leave:request", "organisation:read",
			},
			"Employee": {
				"employee:read", "employee:change-request", "request:read", "request:create", "workflow:read",
				"leave:read", "leave:request", "organisation:read",
			},
			"Internal Auditor": {
				"audit:read", "employee:read", "request:read", "dashboard:read", "organisation:read",
			},
		}
		for roleName, keys := range roleGrants {
			roleID := deterministicID(tenant.id, "role:"+roleName)
			for _, key := range keys {
				if _, err := tx.Exec(ctx, `
					INSERT INTO role_permissions (tenant_id, role_id, permission_id)
					SELECT $1, $2, p.id FROM permissions p WHERE p.resource || ':' || p.action = $3
					ON CONFLICT DO NOTHING
				`, tenant.id, roleID, key); err != nil {
					return err
				}
			}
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
			key  string
			name string
			days float64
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

		departments := map[string]uuid.UUID{
			"engineering": deterministicID(tenant.id, "department:engineering"),
			"operations":  deterministicID(tenant.id, "department:operations"),
		}
		for key, name := range map[string]string{"engineering": "Engineering", "operations": "Operations"} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO departments (id, tenant_id, name) VALUES ($1, $2, $3)
				ON CONFLICT (id) DO NOTHING
			`, departments[key], tenant.id, name); err != nil {
				return err
			}
		}

		positions := map[string]uuid.UUID{
			"engineer":   deterministicID(tenant.id, "position:engineer"),
			"manager":    deterministicID(tenant.id, "position:manager"),
			"hr-partner": deterministicID(tenant.id, "position:hr-partner"),
		}
		for key, title := range map[string]string{"engineer": "Engineer", "manager": "Manager", "hr-partner": "HR Partner"} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO positions (id, tenant_id, title) VALUES ($1, $2, $3)
				ON CONFLICT (id) DO NOTHING
			`, positions[key], tenant.id, title); err != nil {
				return err
			}
		}

		employeeIDs := map[string]uuid.UUID{
			"admin":    deterministicID(tenant.id, "employee:admin"),
			"manager":  deterministicID(tenant.id, "employee:manager"),
			"employee": deterministicID(tenant.id, "employee:employee"),
		}
		managerEmployeeID := employeeIDs["manager"]
		seededEmployees := []struct {
			local      string
			number     string
			department uuid.UUID
			position   uuid.UUID
			manager    *uuid.UUID
		}{
			{"admin", "A-001", departments["operations"], positions["hr-partner"], nil},
			{"manager", "M-001", departments["engineering"], positions["manager"], nil},
			{"employee", "E-001", departments["engineering"], positions["engineer"], &managerEmployeeID},
		}
		for _, employee := range seededEmployees {
			userID := deterministicID(tenant.id, "user:"+employee.local)
			if _, err := tx.Exec(ctx, `
				INSERT INTO employees (id, tenant_id, employee_number, work_email, full_name, department_id, position_id, manager_id, user_id, status, hired_on)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active', current_date)
				ON CONFLICT (id) DO NOTHING
			`, employeeIDs[employee.local], tenant.id, employee.number, employee.local+"@"+tenant.host,
				strings.ToUpper(employee.local[:1])+employee.local[1:], employee.department, employee.position,
				employee.manager, userID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE departments SET manager_employee_id = $1 WHERE tenant_id = $2 AND id = $3`,
			managerEmployeeID, tenant.id, departments["engineering"]); err != nil {
			return err
		}

		for _, definition := range []struct {
			name  string
			rules []string
		}{
			{"Onboarding", []string{"manager", "role:HR Administrator"}},
			{"Employee change", []string{"manager"}},
			{"Leave", []string{"manager"}},
		} {
			definitionID := deterministicID(tenant.id, "workflow:"+definition.name)
			if _, err := tx.Exec(ctx, `
				INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, $3)
				ON CONFLICT (id) DO NOTHING
			`, definitionID, tenant.id, definition.name); err != nil {
				return err
			}
			versionID := deterministicID(tenant.id, "workflow:"+definition.name+":v1")
			if _, err := tx.Exec(ctx, `
				INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active)
				VALUES ($1, $2, $3, 1, true)
				ON CONFLICT (id) DO NOTHING
			`, versionID, tenant.id, definitionID); err != nil {
				return err
			}
			for order, rule := range definition.rules {
				if _, err := tx.Exec(ctx, `
					INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule)
					VALUES ($1, $2, $3, $4, $5)
					ON CONFLICT (version_id, step_order) DO NOTHING
				`, deterministicID(tenant.id, fmt.Sprintf("workflow:%s:step:%d", definition.name, order+1)), tenant.id, versionID, order+1, rule); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func deterministicID(tenantID uuid.UUID, key string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID.String()+":"+key))
}
