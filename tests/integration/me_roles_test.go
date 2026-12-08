package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func meRequest(t *testing.T, f *permissionFixture, userID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: "peopleos_session", Value: f.tokens[userID]})
	f.router.ServeHTTP(rec, req)
	return rec
}

type meBody struct {
	ID       uuid.UUID `json:"id"`
	TenantID uuid.UUID `json:"tenant_id"`
	Roles    []struct {
		ID    uuid.UUID `json:"id"`
		Name  string    `json:"name"`
		Scope string    `json:"scope"`
	} `json:"roles"`
	Permissions []string `json:"permissions"`
}

func decodeMe(t *testing.T, rec *httptest.ResponseRecorder) meBody {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var body meBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestMeReturnsRolesAndPermissions(t *testing.T) {
	f := newPermissionFixture(t)
	body := decodeMe(t, meRequest(t, f, f.userA))
	if len(body.Roles) != 1 || body.Roles[0].ID != f.roleA {
		t.Fatalf("roles = %+v", body.Roles)
	}
	found := false
	for _, key := range body.Permissions {
		if key == "employee:read" {
			found = true
		}
	}
	if !found {
		t.Fatalf("permissions = %v", body.Permissions)
	}
}

func TestMeOmitsInactiveRoles(t *testing.T) {
	f := newPermissionFixture(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE roles SET is_active = false WHERE id = $1`, f.roleA); err != nil {
		t.Fatal(err)
	}
	body := decodeMe(t, meRequest(t, f, f.userA))
	if len(body.Roles) != 0 || len(body.Permissions) != 0 {
		t.Fatalf("roles = %+v permissions = %v", body.Roles, body.Permissions)
	}
}

func TestMeIsTenantScoped(t *testing.T) {
	f := newPermissionFixture(t)
	body := decodeMe(t, meRequest(t, f, f.userB))
	if body.TenantID != f.tenantB || len(body.Roles) != 1 || body.Roles[0].ID != f.roleB {
		t.Fatalf("body = %+v", body)
	}
}
