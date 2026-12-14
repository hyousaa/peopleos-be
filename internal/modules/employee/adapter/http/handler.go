package httpadapter

import (
	"errors"
	"net"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/employee/usecase"
	requestdomain "github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	employees *usecase.Service
	db        database.Querier
}

func NewHandler(employees *usecase.Service, db database.Querier) *Handler {
	return &Handler{employees: employees, db: db}
}

func (h *Handler) List(c *gin.Context) {
	page, perPage, ok := pagination(c)
	if !ok {
		return
	}
	filter := domain.Filter{Status: c.Query("status"), Query: c.Query("q"), Page: page, PerPage: perPage}
	if raw := c.Query("department_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid department id")
			return
		}
		filter.DepartmentID = &id
	}
	principal, _ := requestctx.Get(c.Request.Context())
	employees, total, err := h.employees.List(c.Request.Context(), h.db, principal.TenantID, principal.UserID, filter)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]EmployeeDTO, 0, len(employees))
	for _, employee := range employees {
		data = append(data, employeeDTO(employee))
	}
	c.JSON(http.StatusOK, EmployeeListResponse{Data: data, Meta: Meta{Page: page, PerPage: perPage, Total: total}})
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateEmployeeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "employee_number, work_email, full_name, department_id, position_id and hired_on are required")
		return
	}
	departmentID, err := uuid.Parse(req.DepartmentID)
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid department id")
		return
	}
	positionID, err := uuid.Parse(req.PositionID)
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid position id")
		return
	}
	managerID, ok := optionalUUID(c, req.ManagerID)
	if !ok {
		return
	}
	userID, ok := optionalUUID(c, req.UserID)
	if !ok {
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	employee, err := h.employees.Create(c.Request.Context(), principal.TenantID, principal.UserID, usecase.CreateInput{
		Number:       req.EmployeeNumber,
		WorkEmail:    req.WorkEmail,
		FullName:     req.FullName,
		DepartmentID: departmentID,
		PositionID:   positionID,
		ManagerID:    managerID,
		UserID:       userID,
		Status:       req.Status,
		HiredOn:      req.HiredOn,
	}, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, employeeDTO(employee))
}

func (h *Handler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid employee id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	employee, err := h.employees.Get(c.Request.Context(), h.db, principal.TenantID, principal.UserID, id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, employeeDTO(employee))
}

func (h *Handler) SubmitChange(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid employee id")
		return
	}
	var req ChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "field and new_value are required")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	instanceID, err := h.employees.SubmitChange(c.Request.Context(), h.db, principal.TenantID, principal.UserID, id, req.Field, req.NewValue, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": instanceID, "status": "in_review"})
}

func (h *Handler) History(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid employee id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	entries, err := h.employees.History(c.Request.Context(), h.db, principal.TenantID, principal.UserID, id)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]HistoryEntryDTO, 0, len(entries))
	for _, entry := range entries {
		data = append(data, HistoryEntryDTO{
			Action:      entry.Action,
			ActorUserID: entry.ActorUserID,
			OccurredAt:  entry.OccurredAt,
			Before:      entry.Before,
			After:       entry.After,
		})
	}
	c.JSON(http.StatusOK, HistoryResponse{Data: data})
}

func pagination(c *gin.Context) (int, int, bool) {
	page, perPage := 1, 20
	if raw := c.Query("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_PAGINATION", "page must be a positive integer")
			return 0, 0, false
		}
		page = value
	}
	if raw := c.Query("per_page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_PAGINATION", "per_page must be between 1 and 100")
			return 0, 0, false
		}
		perPage = value
	}
	return page, perPage, true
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
	case errors.Is(err, domain.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "employee is outside your scope")
	case errors.Is(err, domain.ErrEmployeeNotFound):
		httpx.WriteError(c, http.StatusNotFound, "EMPLOYEE_NOT_FOUND", "employee not found")
	case errors.Is(err, domain.ErrEmployeeExists):
		httpx.WriteError(c, http.StatusConflict, "EMPLOYEE_EXISTS", "employee number or work email already in use in this tenant")
	case errors.Is(err, domain.ErrDepartmentNotFound):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "DEPARTMENT_NOT_FOUND", "department not found in tenant")
	case errors.Is(err, domain.ErrPositionNotFound):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "POSITION_NOT_FOUND", "position not found in tenant")
	case errors.Is(err, domain.ErrManagerNotFound):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "MANAGER_NOT_FOUND", "manager not found in tenant")
	case errors.Is(err, domain.ErrInvalidEmployeeInput):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_EMPLOYEE", "invalid employee fields")
	case errors.Is(err, domain.ErrFieldNotAllowed):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "EMPLOYEE_FIELD_NOT_ALLOWED", "this field cannot be changed by request")
	case errors.Is(err, domain.ErrInvalidFieldValue):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_FIELD_VALUE", "the new value is invalid for this field")
	case errors.Is(err, domain.ErrWorkflowNotConfigured):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_NOT_CONFIGURED", "no active Employee change workflow is configured")
	case errors.Is(err, requestdomain.ErrApproverUnresolved):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_APPROVER_UNRESOLVED", "the configured approver rule does not resolve")
	case errors.Is(err, requestdomain.ErrSelfApproval):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-018", "self-approval is not allowed")
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
