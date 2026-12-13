package httpadapter

import (
	"errors"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/organization/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	org *usecase.Service
	db  database.Querier
}

func NewHandler(org *usecase.Service, db database.Querier) *Handler {
	return &Handler{org: org, db: db}
}

func (h *Handler) ListDepartments(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	departments, err := h.org.ListDepartments(c.Request.Context(), h.db, principal.TenantID)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]DepartmentDTO, 0, len(departments))
	for _, department := range departments {
		data = append(data, departmentDTO(department))
	}
	c.JSON(http.StatusOK, DepartmentListResponse{Data: data})
}

func (h *Handler) CreateDepartment(c *gin.Context) {
	var req CreateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "name is required")
		return
	}
	parentID, ok := optionalUUID(c, req.ParentID)
	if !ok {
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	department, err := h.org.CreateDepartment(c.Request.Context(), principal.TenantID, req.Name, parentID, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, departmentDTO(department))
}

func (h *Handler) UpdateDepartment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid department id")
		return
	}
	var req UpdateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	update := usecase.DepartmentUpdate{Name: req.Name}
	if req.ParentID != nil {
		parentID, ok := optionalUUID(c, req.ParentID)
		if !ok {
			return
		}
		update.ParentID = parentID
		update.ClearParent = parentID == nil
	}
	if req.ManagerEmployeeID != nil {
		managerID, ok := optionalUUID(c, req.ManagerEmployeeID)
		if !ok {
			return
		}
		update.ManagerEmployeeID = managerID
		update.ClearManager = managerID == nil
	}
	principal, _ := requestctx.Get(c.Request.Context())
	department, err := h.org.UpdateDepartment(c.Request.Context(), principal.TenantID, id, update, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, departmentDTO(department))
}

func (h *Handler) DeleteDepartment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid department id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	if err := h.org.DeleteDepartment(c.Request.Context(), principal.TenantID, id, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP())); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListPositions(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	positions, err := h.org.ListPositions(c.Request.Context(), h.db, principal.TenantID)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]PositionDTO, 0, len(positions))
	for _, position := range positions {
		data = append(data, positionDTO(position))
	}
	c.JSON(http.StatusOK, PositionListResponse{Data: data})
}

func (h *Handler) CreatePosition(c *gin.Context) {
	var req CreatePositionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "title is required")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	position, err := h.org.CreatePosition(c.Request.Context(), principal.TenantID, req.Title, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, positionDTO(position))
}

func (h *Handler) UpdatePosition(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid position id")
		return
	}
	var req UpdatePositionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	position, err := h.org.UpdatePosition(c.Request.Context(), principal.TenantID, id, req.Title, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, positionDTO(position))
}

func (h *Handler) DeletePosition(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid position id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	if err := h.org.DeletePosition(c.Request.Context(), principal.TenantID, id, principal.UserID, c.GetString("request_id"), net.ParseIP(c.ClientIP())); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Tree(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	tree, err := h.org.Tree(c.Request.Context(), h.db, principal.TenantID)
	if err != nil {
		writeError(c, err)
		return
	}
	departments := make([]DepartmentDTO, 0, len(tree.Departments))
	for _, department := range tree.Departments {
		departments = append(departments, departmentDTO(department))
	}
	positions := make([]PositionDTO, 0, len(tree.Positions))
	for _, position := range tree.Positions {
		positions = append(positions, positionDTO(position))
	}
	c.JSON(http.StatusOK, OrganisationTreeResponse{Departments: departments, Positions: positions})
}

func optionalUUID(c *gin.Context, value *string) (*uuid.UUID, bool) {
	if value == nil || *value == "" {
		return nil, true
	}
	parsed, err := uuid.Parse(*value)
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid referenced id")
		return nil, false
	}
	return &parsed, true
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrDepartmentExists):
		httpx.WriteError(c, http.StatusConflict, "DEPARTMENT_EXISTS", "department name already exists")
	case errors.Is(err, domain.ErrDepartmentInUse):
		httpx.WriteError(c, http.StatusConflict, "DEPARTMENT_IN_USE", "department has active employees or child departments")
	case errors.Is(err, domain.ErrDepartmentCycle):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "DEPARTMENT_CYCLE", "parent would create a cycle")
	case errors.Is(err, domain.ErrDepartmentNotFound):
		httpx.WriteError(c, http.StatusNotFound, "DEPARTMENT_NOT_FOUND", "department not found")
	case errors.Is(err, domain.ErrPositionExists):
		httpx.WriteError(c, http.StatusConflict, "POSITION_EXISTS", "position title already exists")
	case errors.Is(err, domain.ErrPositionInUse):
		httpx.WriteError(c, http.StatusConflict, "POSITION_IN_USE", "position is referenced by an employee")
	case errors.Is(err, domain.ErrPositionNotFound):
		httpx.WriteError(c, http.StatusNotFound, "POSITION_NOT_FOUND", "position not found")
	case errors.Is(err, domain.ErrEmployeeNotFound):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "EMPLOYEE_NOT_FOUND", "manager employee not found in tenant")
	case errors.Is(err, domain.ErrInvalidName):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_NAME", "name must not be empty")
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
