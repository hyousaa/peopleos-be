package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type contractFixture struct {
	*isolationFixture
	cookie *http.Cookie
}

func newContractFixture(t *testing.T) *contractFixture {
	t.Helper()
	f := newIsolationFixture(t)
	ctx := context.Background()
	for _, key := range []string{
		"notification:read", "leave-policy:read", "leave:read", "workflow:read",
		"approval:decide", "role:read",
	} {
		parts := strings.SplitN(key, ":", 2)
		if _, err := f.pool.Exec(ctx, `
			INSERT INTO role_permissions (tenant_id, role_id, permission_id)
			SELECT ur.tenant_id, ur.role_id, p.id
			FROM user_roles ur
			JOIN permissions p ON p.resource = $2 AND p.action = $3
			WHERE ur.user_id = $1
			ON CONFLICT DO NOTHING
		`, f.users["acme"], parts[0], parts[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.pool.Exec(ctx, `UPDATE employees SET user_id = $1 WHERE tenant_id = $2`, f.users["acme"], f.tenants["acme"]); err != nil {
		t.Fatal(err)
	}
	return &contractFixture{isolationFixture: f, cookie: f.login(t, "acme")}
}

func (f *contractFixture) getJSON(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	rec := f.get(t, f.cookie, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d body = %s", path, rec.Code, rec.Body.String())
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return payload
}

func TestEmptyListPayloadsAreArrays(t *testing.T) {
	f := newContractFixture(t)
	tenant := f.tenants["globex"]
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE tenant_id = $1`, tenant); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/api/v1/employees?per_page=100",
		"/api/v1/audit-logs?per_page=100",
		"/api/v1/notifications",
		"/api/v1/leave-types",
		"/api/v1/leaves/balances",
		"/api/v1/workflow-definitions",
		"/api/v1/approvals/pending",
	} {
		payload := f.getJSON(t, path)
		raw, ok := payload["data"]
		if !ok {
			t.Fatalf("%s: missing data field", path)
		}
		if strings.TrimSpace(string(raw)) == "null" {
			t.Fatalf("%s: data is null, want []", path)
		}
		if !strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
			t.Fatalf("%s: data is not an array: %s", path, raw)
		}
	}
}

func TestRoleWithoutPermissionsSerialisesAsEmptyArray(t *testing.T) {
	f := newContractFixture(t)
	ctx := context.Background()
	id := uuid.New()
	if _, err := f.pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, scope) VALUES ($1, $2, $3, 'tenant')`, id, f.tenants["acme"], "Empty "+id.String()); err != nil {
		t.Fatal(err)
	}
	payload := f.getJSON(t, "/api/v1/roles")
	var roles []struct {
		ID          string   `json:"id"`
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(payload["data"], &roles); err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.ID == id.String() {
			if role.Permissions == nil {
				t.Fatal("permissions decoded as null")
			}
			if len(role.Permissions) != 0 {
				t.Fatalf("permissions = %v", role.Permissions)
			}
			return
		}
	}
	t.Fatal("created role missing from the list")
}

func TestPermissionCatalogueUsesLowerCaseKeys(t *testing.T) {
	f := newContractFixture(t)
	payload := f.getJSON(t, "/api/v1/permissions")
	var catalogue []struct {
		Resource string `json:"resource"`
		Action   string `json:"action"`
		Key      string `json:"key"`
	}
	if err := json.Unmarshal(payload["permissions"], &catalogue); err != nil {
		t.Fatal(err)
	}
	if len(catalogue) == 0 {
		t.Fatal("empty permission catalogue")
	}
	for _, item := range catalogue {
		if item.Resource == "" || item.Action == "" || item.Key == "" {
			t.Fatalf("lower-case decode failed: %+v", item)
		}
	}
}

func TestAuditVerifyPayloadShape(t *testing.T) {
	f := newContractFixture(t)
	payload := f.getJSON(t, "/api/v1/audit-logs/verify")
	var result struct {
		Checked   int  `json:"checked"`
		Unchained int  `json:"unchained"`
		OK        bool `json:"ok"`
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if !result.OK {
		t.Fatalf("verify = %+v", result)
	}
}
