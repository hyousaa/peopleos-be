package isolation

import (
	"net/http"
	"strings"
	"testing"
)

func TestForgedTenantQueryIsIgnored(t *testing.T) {
	h := New(t)
	rec := h.Request(t, http.MethodGet, "/api/v1/me?tenant_id="+h.TenantB.String(), "", h.UserA)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), h.TenantA.String()) || strings.Contains(rec.Body.String(), h.TenantB.String()) {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(h.LogOutput.String(), "client_tenant_ignored") {
		t.Fatalf("log = %s", h.LogOutput.String())
	}
}

func TestForgedTenantBodyIsIgnoredAndLogged(t *testing.T) {
	h := New(t)
	body := `{"is_active":true,"tenant_id":"` + h.TenantB.String() + `"}`
	rec := h.Request(t, http.MethodPatch, "/api/v1/roles/"+h.RoleA.String(), body, h.UserA)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), h.TenantB.String()) {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(h.LogOutput.String(), "client_tenant_ignored") {
		t.Fatalf("log = %s", h.LogOutput.String())
	}
}
