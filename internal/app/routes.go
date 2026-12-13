package app

import "github.com/gin-gonic/gin"

type RouteInfo struct {
	Method       string
	Path         string
	Public       bool
	AuthRequired bool
	Permission   string
}

var inventory = []RouteInfo{
	{Method: "GET", Path: "/healthz", Public: true},
	{Method: "GET", Path: "/readyz", Public: true},
	{Method: "POST", Path: "/api/v1/auth/login", Public: true},
	{Method: "POST", Path: "/api/v1/auth/logout", AuthRequired: true},
	{Method: "POST", Path: "/api/v1/auth/password-reset", Public: true},
	{Method: "POST", Path: "/api/v1/auth/password-reset/confirm", Public: true},
	{Method: "GET", Path: "/api/v1/me", AuthRequired: true},
	{Method: "POST", Path: "/api/v1/roles", AuthRequired: true, Permission: "role:create"},
	{Method: "PATCH", Path: "/api/v1/roles/:id", AuthRequired: true, Permission: "role:update"},
	{Method: "DELETE", Path: "/api/v1/roles/:id", AuthRequired: true, Permission: "role:update"},
	{Method: "PUT", Path: "/api/v1/roles/:id/permissions", AuthRequired: true, Permission: "role:update"},
	{Method: "GET", Path: "/api/v1/permissions", AuthRequired: true, Permission: "role:read"},
	{Method: "GET", Path: "/api/v1/users", AuthRequired: true, Permission: "user:read"},
	{Method: "POST", Path: "/api/v1/users", AuthRequired: true, Permission: "user:create"},
	{Method: "PATCH", Path: "/api/v1/users/:id", AuthRequired: true, Permission: "user:update"},
}

func RegisteredRoutes() []RouteInfo {
	result := make([]RouteInfo, len(inventory))
	copy(result, inventory)
	return result
}

func registerRoutes(r *gin.Engine, deps *Dependencies) {
	for _, route := range inventory {
		if route.Path == "/healthz" || route.Path == "/readyz" {
			continue
		}
		handlers := make([]gin.HandlerFunc, 0, 3)
		if route.AuthRequired {
			handlers = append(handlers, RequireSession(deps.Authenticator))
		}
		if route.Permission != "" {
			handlers = append(handlers, RequirePermission(deps.Checker, route.Permission))
		}
		handlers = append(handlers, routeHandler(route, deps))
		r.Handle(route.Method, route.Path, handlers...)
	}
}

func routeHandler(route RouteInfo, deps *Dependencies) gin.HandlerFunc {
	switch {
	case route.Path == "/api/v1/auth/login":
		return deps.Handler.Login
	case route.Path == "/api/v1/auth/logout":
		return deps.Handler.Logout
	case route.Path == "/api/v1/auth/password-reset":
		return deps.Handler.RequestReset
	case route.Path == "/api/v1/auth/password-reset/confirm":
		return deps.Handler.ConfirmReset
	case route.Path == "/api/v1/me":
		return deps.Handler.Me
	case route.Path == "/api/v1/roles" && route.Method == "POST":
		return deps.RoleHandler.Create
	case route.Path == "/api/v1/roles/:id" && route.Method == "PATCH":
		return deps.RoleHandler.Update
	case route.Path == "/api/v1/roles/:id" && route.Method == "DELETE":
		return deps.RoleHandler.Delete
	case route.Path == "/api/v1/roles/:id/permissions":
		return deps.RoleHandler.ReplacePermissions
	case route.Path == "/api/v1/permissions":
		return deps.RoleHandler.Permissions
	case route.Path == "/api/v1/users" && route.Method == "GET":
		return deps.Handler.ListUsers
	case route.Path == "/api/v1/users" && route.Method == "POST":
		return deps.Handler.CreateUser
	case route.Path == "/api/v1/users/:id":
		return deps.Handler.UpdateUser
	default:
		panic("no handler registered for " + route.Method + " " + route.Path)
	}
}
