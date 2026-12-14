package httpadapter

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

type Handler struct {
	telemetry telemetry.Emitter
	login     *usecase.LoginService
	sessions  *usecase.SessionService
	me        *usecase.MeService
	resets    *usecase.ResetService
	users     *usecase.UserService
	checker   authport.PermissionChecker
	tx        database.Transactor
	db        database.Querier
	cfg       config.Config
}

func (h *Handler) SetTelemetry(emitter telemetry.Emitter) {
	h.telemetry = emitter
}

func NewHandler(login *usecase.LoginService, sessions *usecase.SessionService, me *usecase.MeService, resets *usecase.ResetService, users *usecase.UserService, checker authport.PermissionChecker, tx database.Transactor, db database.Querier, cfg config.Config) *Handler {
	return &Handler{login: login, sessions: sessions, me: me, resets: resets, users: users, checker: checker, tx: tx, db: db, cfg: cfg}
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "email and password are required")
		return
	}
	var raw string
	var user domain.User
	var loginErr error
	err := h.tx.WithinTx(c.Request.Context(), func(q database.Querier) error {
		raw, user, loginErr = h.login.Login(c.Request.Context(), q, req.Email, req.Password, req.Tenant, net.ParseIP(c.ClientIP()), c.GetString("request_id"))
		if errors.Is(loginErr, domain.ErrInvalidCredentials) || errors.Is(loginErr, domain.ErrTenantRequired) {
			return nil
		}
		return loginErr
	})
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	if errors.Is(loginErr, domain.ErrTenantRequired) {
		httpx.WriteError(c, http.StatusConflict, "TENANT_REQUIRED", "this email exists in more than one tenant; supply the tenant")
		return
	}
	if loginErr != nil {
		if h.telemetry != nil {
			h.telemetry.Emit(c.Request.Context(), "user_login_failed", map[string]any{"reason_code": "invalid_credentials"})
		}
		httpx.WriteError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
		return
	}
	if h.telemetry != nil {
		h.telemetry.Emit(c.Request.Context(), "user_login_succeeded", map[string]any{"user_id": user.ID})
	}
	maxAge := h.cfg.SessionAbsoluteTimeout
	if maxAge <= 0 {
		maxAge = 12 * time.Hour
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cfg.SessionCookieName, raw, int(maxAge/time.Second), "/", "", h.cfg.CookieSecure, true)
	c.JSON(http.StatusOK, LoginResponse{User: userDTO(user.ID, user.TenantID, user.Email, user.State, nil, nil)})
}

func (h *Handler) Logout(c *gin.Context) {
	raw, err := c.Cookie(h.cfg.SessionCookieName)
	if err != nil {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if err := h.sessions.Revoke(c.Request.Context(), h.db, raw); err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.SetCookie(h.cfg.SessionCookieName, "", -1, "/", "", h.cfg.CookieSecure, true)
	c.Status(http.StatusNoContent)
}

func (h *Handler) Me(c *gin.Context) {
	principal, ok := requestctx.Get(c.Request.Context())
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	view, err := h.me.Get(c.Request.Context(), h.db, principal.TenantID, principal.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "user not found")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.JSON(http.StatusOK, userDTO(view.ID, view.TenantID, view.Email, view.State, view.Roles, view.Permissions))
}

func (h *Handler) RequestReset(c *gin.Context) {
	var req ResetIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "email is required")
		return
	}
	var token string
	var issued bool
	err := h.tx.WithinTx(c.Request.Context(), func(q database.Querier) error {
		var issueErr error
		token, issued, issueErr = h.resets.Issue(c.Request.Context(), q, req.Email, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
		return issueErr
	})
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	body := ResetIssueResponse{Status: "accepted"}
	if issued && h.cfg.ExposeResetToken {
		body.ResetToken = token
	}
	c.JSON(http.StatusAccepted, body)
}

func (h *Handler) ListUsers(c *gin.Context) {
	page, perPage := 1, 20
	if raw := c.Query("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			httpx.WriteError(c, 422, "INVALID_PAGINATION", "page must be a positive integer")
			return
		}
		page = value
	}
	if raw := c.Query("per_page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			httpx.WriteError(c, 422, "INVALID_PAGINATION", "per_page must be between 1 and 100")
			return
		}
		perPage = value
	}
	principal, _ := requestctx.Get(c.Request.Context())
	users, total, err := h.users.List(c.Request.Context(), h.db, principal.TenantID, page, perPage)
	if err != nil {
		httpx.WriteError(c, 500, "INTERNAL", "internal error")
		return
	}
	data := make([]UserListItem, 0, len(users))
	for _, user := range users {
		data = append(data, UserListItem{ID: user.ID, Email: user.Email, State: user.State, EmployeeID: user.EmployeeID, Roles: RoleSummaries(user.Roles)})
	}
	c.JSON(http.StatusOK, UserListResponse{Data: data, Meta: Meta{Page: page, PerPage: perPage, Total: total}})
}

func (h *Handler) CreateUser(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "employee_id, email and password are required")
		return
	}
	employeeID, err := uuid.Parse(req.EmployeeID)
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid employee id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	user, err := h.users.Create(c.Request.Context(), principal.TenantID, employeeID, req.Email, req.Password, req.RoleIDs, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	switch {
	case errors.Is(err, domain.ErrAccountExists):
		httpx.WriteError(c, http.StatusConflict, "ACCOUNT_EXISTS", "employee already has an account")
		return
	case database.IsUniqueViolation(err):
		httpx.WriteError(c, http.StatusConflict, "EMAIL_EXISTS", "email already in use in this tenant")
		return
	case errors.Is(err, domain.ErrRoleNotFound):
		httpx.WriteError(c, 422, "ROLE_NOT_FOUND", "unknown role")
		return
	case errors.Is(err, domain.ErrRoleInactive):
		httpx.WriteError(c, 422, "ROLE_INACTIVE", "inactive role cannot be assigned")
		return
	case errors.Is(err, domain.ErrWeakPassword):
		httpx.WriteError(c, 422, "WEAK_PASSWORD", "password does not meet the policy")
		return
	case errors.Is(err, domain.ErrEmployeeNotFound):
		httpx.WriteError(c, 422, "EMPLOYEE_NOT_FOUND", "employee not found in tenant")
		return
	case err != nil:
		httpx.WriteError(c, 500, "INTERNAL", "internal error")
		return
	}
	c.JSON(http.StatusCreated, UserListItem{ID: user.ID, Email: user.Email, State: user.State, EmployeeID: user.EmployeeID, Roles: []RoleSummaryDTO{}})
}

func (h *Handler) UpdateUser(c *gin.Context) {
	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid user id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	if req.State != nil && *req.State != "active" {
		permissions, err := h.checker.PermissionsForUser(c.Request.Context(), principal.TenantID, principal.UserID)
		if err != nil || permissions == nil {
			httpx.WriteError(c, 500, "INTERNAL", "internal error")
			return
		}
		if _, ok := permissions["user:deactivate"]; !ok {
			httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "permission denied")
			return
		}
	}
	view, err := h.users.Update(c.Request.Context(), principal.TenantID, id, principal.UserID, req.State, req.RoleIDs, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	switch {
	case errors.Is(err, domain.ErrSelfRoleChange):
		httpx.WriteError(c, http.StatusForbidden, "SELF_ROLE_CHANGE", "cannot change your own roles")
		return
	case errors.Is(err, domain.ErrUserNotFound):
		httpx.WriteError(c, http.StatusNotFound, "USER_NOT_FOUND", "user not found")
		return
	case errors.Is(err, domain.ErrRoleNotFound):
		httpx.WriteError(c, 422, "ROLE_NOT_FOUND", "unknown role")
		return
	case errors.Is(err, domain.ErrRoleInactive):
		httpx.WriteError(c, 422, "ROLE_INACTIVE", "inactive role cannot be assigned")
		return
	case errors.Is(err, domain.ErrInvalidState):
		httpx.WriteError(c, 422, "INVALID_STATE", "invalid account state")
		return
	case err != nil:
		httpx.WriteError(c, 500, "INTERNAL", "internal error")
		return
	}
	c.JSON(http.StatusOK, UserListItem{ID: view.ID, Email: view.Email, State: view.State, EmployeeID: view.EmployeeID, Roles: RoleSummaries(view.Roles)})
}

func (h *Handler) ConfirmReset(c *gin.Context) {
	var req ResetConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "token and new_password are required")
		return
	}
	err := h.tx.WithinTx(c.Request.Context(), func(q database.Querier) error {
		return h.resets.Confirm(c.Request.Context(), q, req.Token, req.NewPassword, c.GetString("request_id"))
	})
	switch {
	case errors.Is(err, domain.ErrWeakPassword):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WEAK_PASSWORD", "password does not meet the policy")
		return
	case errors.Is(err, domain.ErrInvalidResetToken):
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_RESET_TOKEN", "invalid or expired reset token")
		return
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.Status(http.StatusNoContent)
}
