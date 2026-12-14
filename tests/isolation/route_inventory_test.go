package isolation

import (
	"strings"
	"testing"

	"github.com/hyousaa/peopleos-be/internal/app"
)

func TestEveryRouteIsProtected(t *testing.T) {
	for _, route := range app.RegisteredRoutes() {
		if !route.Public && !route.AuthRequired {
			t.Fatalf("%s %s is not public and has no session guard", route.Method, route.Path)
		}
	}
}

func TestPublicAllowListIsExact(t *testing.T) {
	want := map[string]bool{
		"GET /healthz":                             true,
		"GET /readyz":                              true,
		"GET /metrics":                             true,
		"POST /api/v1/auth/login":                  true,
		"POST /api/v1/auth/password-reset":         true,
		"POST /api/v1/auth/password-reset/confirm": true,
	}
	var got int
	for _, route := range app.RegisteredRoutes() {
		if !route.Public {
			continue
		}
		got++
		if !want[route.Method+" "+route.Path] {
			t.Fatalf("unexpected public route: %s %s", route.Method, route.Path)
		}
	}
	if got != len(want) {
		t.Fatalf("public routes = %d want %d", got, len(want))
	}
}

func TestBusinessRoutesNameAPermission(t *testing.T) {
	for _, route := range app.RegisteredRoutes() {
		if strings.HasPrefix(route.Path, "/api/v1/auth") || route.Path == "/api/v1/me" ||
			route.Path == "/healthz" || route.Path == "/readyz" || route.Path == "/metrics" ||
			route.Path == "/api/v1/notifications" || strings.HasPrefix(route.Path, "/api/v1/notifications/") ||
			route.Path == "/api/v1/dashboard/summary" {
			continue
		}
		if route.Permission == "" {
			t.Fatalf("%s %s has no permission", route.Method, route.Path)
		}
	}
}
