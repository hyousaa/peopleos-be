package app

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hyousaa/peopleos-be/internal/platform/ratelimit"
)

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
	{Method: "GET", Path: "/metrics", Public: true},
	{Method: "POST", Path: "/api/v1/auth/login", Public: true},
	{Method: "POST", Path: "/api/v1/auth/logout", AuthRequired: true},
	{Method: "POST", Path: "/api/v1/auth/password-reset", Public: true},
	{Method: "POST", Path: "/api/v1/auth/password-reset/confirm", Public: true},
	{Method: "GET", Path: "/api/v1/me", AuthRequired: true},
	{Method: "GET", Path: "/api/v1/roles", AuthRequired: true, Permission: "role:read"},
	{Method: "POST", Path: "/api/v1/roles", AuthRequired: true, Permission: "role:create"},
	{Method: "PATCH", Path: "/api/v1/roles/:id", AuthRequired: true, Permission: "role:update"},
	{Method: "DELETE", Path: "/api/v1/roles/:id", AuthRequired: true, Permission: "role:update"},
	{Method: "PUT", Path: "/api/v1/roles/:id/permissions", AuthRequired: true, Permission: "role:update"},
	{Method: "GET", Path: "/api/v1/permissions", AuthRequired: true, Permission: "role:read"},
	{Method: "GET", Path: "/api/v1/users", AuthRequired: true, Permission: "user:read"},
	{Method: "POST", Path: "/api/v1/users", AuthRequired: true, Permission: "user:create"},
	{Method: "PATCH", Path: "/api/v1/users/:id", AuthRequired: true, Permission: "user:update"},
	{Method: "GET", Path: "/api/v1/departments", AuthRequired: true, Permission: "organisation:read"},
	{Method: "POST", Path: "/api/v1/departments", AuthRequired: true, Permission: "department:create"},
	{Method: "PATCH", Path: "/api/v1/departments/:id", AuthRequired: true, Permission: "department:update"},
	{Method: "DELETE", Path: "/api/v1/departments/:id", AuthRequired: true, Permission: "department:update"},
	{Method: "GET", Path: "/api/v1/positions", AuthRequired: true, Permission: "organisation:read"},
	{Method: "POST", Path: "/api/v1/positions", AuthRequired: true, Permission: "position:create"},
	{Method: "PATCH", Path: "/api/v1/positions/:id", AuthRequired: true, Permission: "position:update"},
	{Method: "DELETE", Path: "/api/v1/positions/:id", AuthRequired: true, Permission: "position:update"},
	{Method: "GET", Path: "/api/v1/organisation/tree", AuthRequired: true, Permission: "organisation:read"},
	{Method: "GET", Path: "/api/v1/employees", AuthRequired: true, Permission: "employee:read"},
	{Method: "POST", Path: "/api/v1/employees", AuthRequired: true, Permission: "employee:create"},
	{Method: "GET", Path: "/api/v1/employees/:id", AuthRequired: true, Permission: "employee:read"},
	{Method: "GET", Path: "/api/v1/employees/:id/history", AuthRequired: true, Permission: "employee:read"},
	{Method: "POST", Path: "/api/v1/employees/:id/change-requests", AuthRequired: true, Permission: "employee:change-request"},
	{Method: "GET", Path: "/api/v1/workflow-definitions", AuthRequired: true, Permission: "workflow:read"},
	{Method: "POST", Path: "/api/v1/workflow-definitions", AuthRequired: true, Permission: "workflow:configure"},
	{Method: "POST", Path: "/api/v1/workflow-definitions/:id/versions/:version/activate", AuthRequired: true, Permission: "workflow:configure"},
	{Method: "POST", Path: "/api/v1/workflows/requests", AuthRequired: true, Permission: "request:create"},
	{Method: "GET", Path: "/api/v1/workflows/requests", AuthRequired: true, Permission: "request:read"},
	{Method: "GET", Path: "/api/v1/workflows/requests/:id", AuthRequired: true, Permission: "request:read"},
	{Method: "GET", Path: "/api/v1/approvals/pending", AuthRequired: true, Permission: "approval:decide"},
	{Method: "POST", Path: "/api/v1/approvals/:taskId/approve", AuthRequired: true, Permission: "approval:decide"},
	{Method: "POST", Path: "/api/v1/approvals/:taskId/reject", AuthRequired: true, Permission: "approval:decide"},
	{Method: "GET", Path: "/api/v1/leaves/balances", AuthRequired: true, Permission: "leave:read"},
	{Method: "POST", Path: "/api/v1/leaves", AuthRequired: true, Permission: "leave:request"},
	{Method: "GET", Path: "/api/v1/leaves", AuthRequired: true, Permission: "leave:read"},
	{Method: "POST", Path: "/api/v1/leaves/:instanceId/cancel", AuthRequired: true, Permission: "leave:request"},
	{Method: "GET", Path: "/api/v1/notifications", AuthRequired: true},
	{Method: "PATCH", Path: "/api/v1/notifications/:id", AuthRequired: true},
	{Method: "GET", Path: "/api/v1/audit-logs", AuthRequired: true, Permission: "audit:read"},
	{Method: "GET", Path: "/api/v1/audit-logs/verify", AuthRequired: true, Permission: "audit:read"},
	{Method: "GET", Path: "/api/v1/audit-logs/export", AuthRequired: true, Permission: "audit:read"},
	{Method: "GET", Path: "/api/v1/dashboard/summary", AuthRequired: true},
	{Method: "GET", Path: "/api/v1/leave-types", AuthRequired: true, Permission: "leave-policy:read"},
	{Method: "POST", Path: "/api/v1/leave-types", AuthRequired: true, Permission: "leave-policy:manage"},
	{Method: "PATCH", Path: "/api/v1/leave-types/:id", AuthRequired: true, Permission: "leave-policy:manage"},
	{Method: "DELETE", Path: "/api/v1/leave-types/:id", AuthRequired: true, Permission: "leave-policy:manage"},
}

func RegisteredRoutes() []RouteInfo {
	result := make([]RouteInfo, len(inventory))
	copy(result, inventory)
	return result
}

func registerRoutes(r *gin.Engine, deps *Dependencies, authLimiter, writeLimiter *ratelimit.Limiter) {
	for _, route := range inventory {
		if route.Path == "/healthz" || route.Path == "/readyz" || route.Path == "/metrics" {
			continue
		}
		handlers := make([]gin.HandlerFunc, 0, 4)
		if route.Public && strings.HasPrefix(route.Path, "/api/v1/auth/") {
			handlers = append(handlers, LimitAuth(authLimiter))
		}
		if route.AuthRequired {
			handlers = append(handlers, RequireSession(deps.Authenticator))
			if route.Method != "GET" {
				handlers = append(handlers, LimitUser(writeLimiter))
			}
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
	case route.Path == "/api/v1/roles" && route.Method == "GET":
		return deps.RoleHandler.List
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
	case route.Path == "/api/v1/departments" && route.Method == "GET":
		return deps.OrgHandler.ListDepartments
	case route.Path == "/api/v1/departments" && route.Method == "POST":
		return deps.OrgHandler.CreateDepartment
	case route.Path == "/api/v1/departments/:id" && route.Method == "PATCH":
		return deps.OrgHandler.UpdateDepartment
	case route.Path == "/api/v1/departments/:id":
		return deps.OrgHandler.DeleteDepartment
	case route.Path == "/api/v1/positions" && route.Method == "GET":
		return deps.OrgHandler.ListPositions
	case route.Path == "/api/v1/positions" && route.Method == "POST":
		return deps.OrgHandler.CreatePosition
	case route.Path == "/api/v1/positions/:id" && route.Method == "PATCH":
		return deps.OrgHandler.UpdatePosition
	case route.Path == "/api/v1/positions/:id":
		return deps.OrgHandler.DeletePosition
	case route.Path == "/api/v1/organisation/tree":
		return deps.OrgHandler.Tree
	case route.Path == "/api/v1/employees" && route.Method == "GET":
		return deps.EmpHandler.List
	case route.Path == "/api/v1/employees" && route.Method == "POST":
		return deps.EmpHandler.Create
	case route.Path == "/api/v1/employees/:id" && route.Method == "GET":
		return deps.EmpHandler.Get
	case route.Path == "/api/v1/employees/:id/history":
		return deps.EmpHandler.History
	case route.Path == "/api/v1/employees/:id/change-requests":
		return deps.EmpHandler.SubmitChange
	case route.Path == "/api/v1/workflow-definitions" && route.Method == "GET":
		return deps.WfHandler.List
	case route.Path == "/api/v1/workflow-definitions" && route.Method == "POST":
		return deps.WfHandler.Configure
	case route.Path == "/api/v1/workflow-definitions/:id/versions/:version/activate":
		return deps.WfHandler.Activate
	case route.Path == "/api/v1/workflows/requests" && route.Method == "POST":
		return deps.ReqHandler.Submit
	case route.Path == "/api/v1/workflows/requests" && route.Method == "GET":
		return deps.ReqHandler.List
	case route.Path == "/api/v1/workflows/requests/:id":
		return deps.ReqHandler.Detail
	case route.Path == "/api/v1/approvals/pending":
		return deps.ReqHandler.Pending
	case route.Path == "/api/v1/approvals/:taskId/approve":
		return deps.ReqHandler.Approve
	case route.Path == "/api/v1/approvals/:taskId/reject":
		return deps.ReqHandler.Reject
	case route.Path == "/api/v1/leaves/balances":
		return deps.LeaveHandler.Balances
	case route.Path == "/api/v1/leaves" && route.Method == "POST":
		return deps.LeaveHandler.Submit
	case route.Path == "/api/v1/leaves" && route.Method == "GET":
		return deps.LeaveHandler.History
	case route.Path == "/api/v1/leaves/:instanceId/cancel":
		return deps.LeaveHandler.Cancel
	case route.Path == "/api/v1/notifications" && route.Method == "GET":
		return deps.NotifHandler.List
	case route.Path == "/api/v1/notifications/:id":
		return deps.NotifHandler.MarkRead
	case route.Path == "/api/v1/audit-logs":
		return deps.AuditHandler.List
	case route.Path == "/api/v1/audit-logs/verify":
		return deps.AuditHandler.Verify
	case route.Path == "/api/v1/audit-logs/export":
		return deps.AuditHandler.Export
	case route.Path == "/api/v1/dashboard/summary":
		return deps.DashHandler.Summary
	case route.Path == "/api/v1/leave-types" && route.Method == "GET":
		return deps.LeaveHandler.ListTypes
	case route.Path == "/api/v1/leave-types" && route.Method == "POST":
		return deps.LeaveHandler.CreateType
	case route.Path == "/api/v1/leave-types/:id" && route.Method == "PATCH":
		return deps.LeaveHandler.UpdateType
	case route.Path == "/api/v1/leave-types/:id":
		return deps.LeaveHandler.DeleteType
	default:
		panic("no handler registered for " + route.Method + " " + route.Path)
	}
}
