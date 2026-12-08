package isolation

import (
	"context"
	"net/http"
	"testing"
)

func TestRoleFromOtherTenantIs404(t *testing.T) {
	h := New(t)
	rec := h.Request(t, http.MethodDelete, "/api/v1/roles/"+h.RoleB.String(), "", h.UserA)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestUserFromOtherTenantIs404(t *testing.T) {
	h := New(t)
	rec := h.Request(t, http.MethodPatch, "/api/v1/users/"+h.UserB.String(), `{"state":"inactive"}`, h.UserA)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestCrossTenantUpdateChangesNothing(t *testing.T) {
	h := New(t)
	ctx := context.Background()
	rec := h.Request(t, http.MethodPatch, "/api/v1/roles/"+h.RoleB.String(), `{"is_active":false}`, h.UserA)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var active bool
	if err := h.Pool.QueryRow(ctx, `SELECT is_active FROM roles WHERE id = $1`, h.RoleB).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Fatal("tenant B role was changed")
	}
	rec = h.Request(t, http.MethodPatch, "/api/v1/users/"+h.UserB.String(), `{"state":"suspended"}`, h.UserA)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("user status = %d body = %s", rec.Code, rec.Body.String())
	}
	var state string
	if err := h.Pool.QueryRow(ctx, `SELECT state::text FROM users WHERE id = $1`, h.UserB).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "active" {
		t.Fatalf("tenant B user state = %s", state)
	}
}
