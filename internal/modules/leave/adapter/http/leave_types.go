package httpadapter

import (
	"errors"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type LeaveTypeDTO struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	AnnualDays float64   `json:"annual_days"`
}

type LeaveTypeListResponse struct {
	Data []LeaveTypeDTO `json:"data"`
}

type CreateLeaveTypeRequest struct {
	Name       string  `json:"name" binding:"required"`
	AnnualDays float64 `json:"annual_days"`
}

type UpdateLeaveTypeRequest struct {
	Name       *string  `json:"name"`
	AnnualDays *float64 `json:"annual_days"`
}

func (h *Handler) ListTypes(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	types, err := h.leaves.ListTypes(c.Request.Context(), h.db, principal.TenantID)
	if err != nil {
		writeTypeError(c, err)
		return
	}
	data := make([]LeaveTypeDTO, 0, len(types))
	for _, leaveType := range types {
		data = append(data, LeaveTypeDTO{ID: leaveType.ID, Name: leaveType.Name, AnnualDays: leaveType.AnnualDays})
	}
	c.JSON(http.StatusOK, LeaveTypeListResponse{Data: data})
}

func (h *Handler) CreateType(c *gin.Context) {
	var req CreateLeaveTypeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "name is required")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	leaveType, err := h.leaves.CreateType(c.Request.Context(), principal.TenantID, principal.UserID, req.Name, req.AnnualDays, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeTypeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, LeaveTypeDTO{ID: leaveType.ID, Name: leaveType.Name, AnnualDays: leaveType.AnnualDays})
}

func (h *Handler) UpdateType(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid leave type id")
		return
	}
	var req UpdateLeaveTypeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	leaveType, err := h.leaves.UpdateType(c.Request.Context(), principal.TenantID, principal.UserID, id, req.Name, req.AnnualDays, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeTypeError(c, err)
		return
	}
	c.JSON(http.StatusOK, LeaveTypeDTO{ID: leaveType.ID, Name: leaveType.Name, AnnualDays: leaveType.AnnualDays})
}

func (h *Handler) DeleteType(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid leave type id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	if err := h.leaves.DeleteType(c.Request.Context(), principal.TenantID, principal.UserID, id, c.GetString("request_id"), net.ParseIP(c.ClientIP())); err != nil {
		writeTypeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeTypeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrTypeExists):
		httpx.WriteError(c, http.StatusConflict, "LEAVE_TYPE_EXISTS", "leave type name already exists")
	case errors.Is(err, domain.ErrTypeInUse):
		httpx.WriteError(c, http.StatusConflict, "LEAVE_TYPE_IN_USE", "leave type is referenced by a balance")
	case errors.Is(err, domain.ErrTypeNotFound):
		httpx.WriteError(c, http.StatusNotFound, "LEAVE_TYPE_NOT_FOUND", "leave type not found")
	case errors.Is(err, domain.ErrInvalidType):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_LEAVE_TYPE", "name and non-negative annual days are required")
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
