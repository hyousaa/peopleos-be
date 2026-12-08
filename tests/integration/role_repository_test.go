package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"

	authdomain "github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
)

func TestCatalogueMatchesSeed(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	rows, err := h.Pool.Query(ctx, `SELECT resource, action FROM permissions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seed := map[string]bool{}
	for rows.Next() {
		var resource, action string
		if err := rows.Scan(&resource, &action); err != nil {
			t.Fatal(err)
		}
		seed[resource+":"+action] = true
	}
	for _, permission := range authdomain.Catalogue() {
		if !seed[permission.Key] {
			t.Fatalf("catalogue key %s is not seeded", permission.Key)
		}
	}
	if len(seed) != len(authdomain.Catalogue()) {
		t.Fatalf("seed = %d catalogue = %d", len(seed), len(authdomain.Catalogue()))
	}
}

func TestRoleRepositoryTenantScopeAndConstraints(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenantA, tenantB := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{tenantA, tenantB} {
		if _, err := h.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, "tenant "+id.String()); err != nil {
			t.Fatal(err)
		}
	}
	repo := authpostgres.NewRoleRepository()
	roleA := authdomain.Role{ID: uuid.New(), TenantID: tenantA, Name: "Manager", Scope: "tenant", IsActive: true}
	roleB := authdomain.Role{ID: uuid.New(), TenantID: tenantB, Name: "Manager", Scope: "tenant", IsActive: true}
	if err := repo.Create(ctx, h.Pool, roleA); err != nil {
		t.Fatal(err)
	}
	if err := repo.Create(ctx, h.Pool, roleB); err != nil {
		t.Fatal(err)
	}
	if err := repo.Create(ctx, h.Pool, authdomain.Role{ID: uuid.New(), TenantID: tenantA, Name: "Manager", Scope: "own"}); err == nil {
		t.Fatal("duplicate role name in one tenant must fail")
	}
	listA, err := repo.List(ctx, h.Pool, tenantA)
	if err != nil {
		t.Fatal(err)
	}
	if len(listA) != 1 || listA[0].ID != roleA.ID {
		t.Fatalf("tenant A roles = %+v", listA)
	}
	if _, err := repo.Get(ctx, h.Pool, tenantA, roleB.ID); err == nil {
		t.Fatal("tenant B role must not be visible to tenant A")
	}

	count, err := repo.CountUserAssignments(ctx, h.Pool, tenantA, roleA.ID)
	if err != nil || count != 0 {
		t.Fatalf("assignments = %d err = %v", count, err)
	}
	var permissionID uuid.UUID
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM permissions WHERE resource = 'role' AND action = 'read'`).Scan(&permissionID); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReplacePermissions(ctx, h.Pool, tenantA, roleA.ID, []uuid.UUID{permissionID}); err != nil {
		t.Fatal(err)
	}
	keys, err := repo.PermissionsForRole(ctx, h.Pool, tenantA, roleA.ID)
	if err != nil || len(keys) != 1 || keys[0] != "role:read" {
		t.Fatalf("permissions = %v err = %v", keys, err)
	}
	if err := repo.Update(ctx, h.Pool, tenantA, roleA.ID, false); err != nil {
		t.Fatal(err)
	}
	keys, err = repo.PermissionsForRole(ctx, h.Pool, tenantA, roleA.ID)
	if err != nil || len(keys) != 0 {
		t.Fatalf("inactive role permissions = %v err = %v", keys, err)
	}
	if err := repo.Delete(ctx, h.Pool, tenantA, roleA.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, h.Pool, tenantA, roleA.ID); err == nil {
		t.Fatal("deleted role must not be returned")
	}
}
