package httpadapter

import (
	"errors"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/authorization/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	roles *usecase.RoleService
}

func NewHandler(roles *usecase.RoleService) *Handler {
	return &Handler{roles: roles}
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "name and scope are required")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	role, err := h.roles.Create(c.Request.Context(), principal.TenantID, req.Name, req.Scope, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if errors.Is(err, domain.ErrRoleExists) {
		httpx.WriteError(c, http.StatusConflict, "ROLE_EXISTS", "role name already exists")
		return
	}
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.JSON(http.StatusCreated, roleDTO(role.ID, role.Name, role.Scope, role.IsActive))
}

func (h *Handler) Update(c *gin.Context) {
	var req UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid role id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	role, err := h.roles.Update(c.Request.Context(), principal.TenantID, id, req.Name, req.IsActive, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	switch {
	case errors.Is(err, domain.ErrRoleNotFound), errors.Is(err, domain.ErrRoleExists):
		writeRoleError(c, err)
		return
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.JSON(http.StatusOK, roleDTO(role.ID, role.Name, role.Scope, role.IsActive))
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid role id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	err = h.roles.Delete(c.Request.Context(), principal.TenantID, id, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeRoleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeRoleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrRoleExists):
		httpx.WriteError(c, http.StatusConflict, "ROLE_EXISTS", "role name already exists")
	case errors.Is(err, domain.ErrRoleInUse):
		httpx.WriteError(c, http.StatusConflict, "ROLE_IN_USE", "role is assigned to users")
	case errors.Is(err, domain.ErrRoleSystem):
		httpx.WriteError(c, http.StatusConflict, "ROLE_SYSTEM", "system role cannot be deleted")
	default:
		httpx.WriteError(c, http.StatusNotFound, "ROLE_NOT_FOUND", "role not found")
	}
}
