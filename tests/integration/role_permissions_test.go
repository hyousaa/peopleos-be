package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	authdomain "github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
)

func TestAddingPermissionGrantsCapabilityOnSecondRequest(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `
		DELETE FROM role_permissions rp USING permissions p
		WHERE rp.role_id = $1 AND rp.permission_id = p.id
		  AND p.resource = 'employee' AND p.action = 'read'
	`, f.roleA); err != nil {
		t.Fatal(err)
	}
	if rec := f.probe(t, f.userA); rec.Code != http.StatusForbidden {
		t.Fatalf("before = %d", rec.Code)
	}
	rec := roleRequest(t, f, http.MethodPut, "/api/v1/roles/"+f.roleA.String()+"/permissions", `{"permissions":["employee:read"]}`, f.userA)
	if rec.Code != http.StatusOK {
		t.Fatalf("replace = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec := f.probe(t, f.userA); rec.Code != http.StatusOK {
		t.Fatalf("after = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestUnknownPermissionIs422(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	rec := roleRequest(t, f, http.MethodPut, "/api/v1/roles/"+f.roleA.String()+"/permissions", `{"permissions":["bogus:key"]}`, f.userA)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "BR-INVALID-PERMISSION") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestReplacementIsAtomic(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:update")
	rec := roleRequest(t, f, http.MethodPut, "/api/v1/roles/"+f.roleA.String()+"/permissions", `{"permissions":["employee:read"]}`, f.userA)
	if rec.Code != http.StatusOK {
		t.Fatalf("first replace = %d", rec.Code)
	}
	grantRolePermissions(t, f, f.userA, "role:update")
	rec = roleRequest(t, f, http.MethodPut, "/api/v1/roles/"+f.roleA.String()+"/permissions", `{"permissions":["employee:read","bogus:key"]}`, f.userA)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid replace = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec := f.probe(t, f.userA); rec.Code != http.StatusOK {
		t.Fatalf("permission lost after failed replace = %d", rec.Code)
	}
}

func TestPermissionListIsCatalogue(t *testing.T) {
	f := newPermissionFixture(t)
	grantRolePermissions(t, f, f.userA, "role:read")
	rec := roleRequest(t, f, http.MethodGet, "/api/v1/permissions", "", f.userA)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Permissions []authdomain.Permission `json:"permissions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Permissions) != len(authdomain.Catalogue()) {
		t.Fatalf("permissions = %d want %d", len(body.Permissions), len(authdomain.Catalogue()))
	}
	for i, permission := range body.Permissions {
		if permission.Key != authdomain.Catalogue()[i].Key {
			t.Fatalf("permission %d = %s want %s", i, permission.Key, authdomain.Catalogue()[i].Key)
		}
	}
}
