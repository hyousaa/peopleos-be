package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"testing"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/app"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

var routeParam = regexp.MustCompile(`:[A-Za-z]+`)

type roleProfile struct {
	name    string
	permits map[string]bool
}

func profile(keys ...string) map[string]bool {
	result := make(map[string]bool, len(keys))
	for _, key := range keys {
		result[key] = true
	}
	return result
}

// Profiles mirror the role columns in DPP 08-security/access-control-matrix.md.
func authorizationProfiles() []roleProfile {
	admin := []string{
		"approval:decide", "approval:read", "audit:read", "dashboard:read",
		"department:create", "department:deactivate", "department:read", "department:update",
		"employee:change-request", "employee:create", "employee:read", "employee:update",
		"leave-policy:manage", "leave-policy:read", "leave:read", "leave:request",
		"organisation:read", "position:create", "position:deactivate", "position:read", "position:update",
		"request:cancel", "request:create", "request:read",
		"role:create", "role:deactivate", "role:read", "role:update",
		"user:create", "user:deactivate", "user:read", "user:update",
		"workflow:configure", "workflow:read",
	}
	hr := []string{
		"approval:read", "audit:read", "dashboard:read", "department:read",
		"employee:change-request", "employee:create", "employee:read", "employee:update",
		"leave-policy:manage", "leave-policy:read", "leave:read", "leave:request",
		"organisation:read", "position:create", "position:deactivate", "position:read", "position:update",
		"request:create", "request:read", "user:read", "workflow:configure", "workflow:read",
	}
	manager := []string{
		"approval:decide", "approval:read", "dashboard:read", "employee:read",
		"leave:read", "organisation:read", "request:read", "user:read",
	}
	employee := []string{
		"employee:change-request", "employee:read", "leave:read", "leave:request",
		"request:cancel", "request:create", "request:read",
	}
	auditor := []string{
		"approval:read", "audit:read", "department:read", "employee:read",
		"leave-policy:read", "leave:read", "organisation:read", "position:read",
		"request:read", "role:read", "workflow:read",
	}
	return []roleProfile{
		{name: "system-administrator", permits: profile(admin...)},
		{name: "hr-administrator", permits: profile(hr...)},
		{name: "department-manager", permits: profile(manager...)},
		{name: "employee", permits: profile(employee...)},
		{name: "internal-auditor", permits: profile(auditor...)},
	}
}

func TestEveryRoleMatchesThePermissionMatrix(t *testing.T) {
	f := newPermissionFixture(t)
	pool, err := database.Open(context.Background(), TestDBURL())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	deps := app.NewDependencies(config.Config{
		DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session",
		AuthRatePerMin: 100000, WriteRatePerMin: 100000, RateBurst: 100000,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)), pool)
	f.router = app.NewAPIRouter(deps)
	ctx := context.Background()

	for _, p := range authorizationProfiles() {
		t.Run(p.name, func(t *testing.T) {
			if _, err := f.pool.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, f.roleA); err != nil {
				t.Fatal(err)
			}
			for key := range p.permits {
				grantRolePermissions(t, f, f.userA, key)
			}
			rec := roleRequest(t, f, http.MethodGet, "/api/v1/notifications", "", f.userA)
			if rec.Code == http.StatusForbidden {
				t.Error("notifications must be readable by every role")
			}
			for _, route := range app.RegisteredRoutes() {
				permission := route.Permission
				if permission == "" {
					if route.Path != "/api/v1/dashboard/summary" {
						continue
					}
					permission = "dashboard:read"
				}
				if route.Public || !route.AuthRequired {
					continue
				}
				path := routeParam.ReplaceAllString(route.Path, uuid.New().String())
				body := ""
				if route.Method != http.MethodGet && route.Method != http.MethodDelete {
					body = "{}"
				}
				rec := roleRequest(t, f, route.Method, path, body, f.userA)
				allowed := p.permits[permission]
				if allowed && rec.Code == http.StatusForbidden {
					t.Errorf("%s %s: expected access, got 403: %s", route.Method, route.Path, rec.Body.String())
				}
				if !allowed && rec.Code != http.StatusForbidden {
					t.Errorf("%s %s: expected 403, got %d: %s", route.Method, route.Path, rec.Code, rec.Body.String())
				}
			}
		})
	}
}
