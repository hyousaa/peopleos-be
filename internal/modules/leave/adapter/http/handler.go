package httpadapter

import (
	"errors"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/leave/usecase"
	requestdomain "github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	leaves *usecase.Service
	db     database.Querier
}

func NewHandler(leaves *usecase.Service, db database.Querier) *Handler {
	return &Handler{leaves: leaves, db: db}
}

func (h *Handler) Balances(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	balances, err := h.leaves.Balances(c.Request.Context(), h.db, principal.TenantID, principal.UserID)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]BalanceDTO, 0, len(balances))
	for _, balance := range balances {
		data = append(data, BalanceDTO{LeaveTypeID: balance.LeaveTypeID, Name: balance.Name, Remaining: balance.Remaining})
	}
	c.JSON(http.StatusOK, BalanceListResponse{Data: data})
}

func (h *Handler) Submit(c *gin.Context) {
	var req SubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "leave_type_id, start_date and end_date are required")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	instance, err := h.leaves.Submit(c.Request.Context(), h.db, principal.TenantID, principal.UserID, domain.RequestInput{
		LeaveTypeID: req.LeaveTypeID,
		StartDate:   req.StartDate,
		EndDate:     req.EndDate,
	}, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": instance.ID, "status": instance.Status})
}

func (h *Handler) History(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	items, err := h.leaves.History(c.Request.Context(), h.db, principal.TenantID, principal.UserID)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]HistoryItemDTO, 0, len(items))
	for _, item := range items {
		data = append(data, historyDTO(item))
	}
	c.JSON(http.StatusOK, HistoryResponse{Data: data})
}

func (h *Handler) Cancel(c *gin.Context) {
	instanceID, err := uuid.Parse(c.Param("instanceId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid leave request id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	item, err := h.leaves.Cancel(c.Request.Context(), h.db, principal.TenantID, principal.UserID, instanceID, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, historyDTO(item))
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrTypeNotFound):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "LEAVE_TYPE_NOT_FOUND", "leave type not found or inactive")
	case errors.Is(err, domain.ErrInvalidDates):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-024", "start date must not be after end date")
	case errors.Is(err, domain.ErrNonWorkingRange):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-026", "the range contains no working days")
	case errors.Is(err, domain.ErrInsufficientBalance):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-027", "insufficient leave balance")
	case errors.Is(err, domain.ErrOverlap):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-031", "dates overlap an approved leave")
	case errors.Is(err, domain.ErrWorkflowNotConfigured):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_NOT_CONFIGURED", "no active Leave workflow is configured")
	case errors.Is(err, domain.ErrRequesterInactive):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-010", "an inactive employee cannot create requests")
	case errors.Is(err, domain.ErrRequesterMissing):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "REQUESTER_NOT_FOUND", "your account has no employee record")
	case errors.Is(err, domain.ErrNotRequester):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "only the requester may cancel")
	case errors.Is(err, domain.ErrTerminal):
		httpx.WriteError(c, http.StatusConflict, "REQUEST_TERMINAL", "request is already terminal")
	case errors.Is(err, domain.ErrInstanceNotFound):
		httpx.WriteError(c, http.StatusNotFound, "LEAVE_NOT_FOUND", "leave request not found")
	case errors.Is(err, domain.ErrBalanceMissing):
		httpx.WriteError(c, http.StatusConflict, "BALANCE_MISSING", "leave balance is missing")
	case errors.Is(err, requestdomain.ErrApproverUnresolved):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_APPROVER_UNRESOLVED", "the configured approver rule does not resolve")
	case errors.Is(err, requestdomain.ErrSelfApproval):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-018", "self-approval is not allowed")
	case errors.Is(err, requestdomain.ErrRequesterInactive):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-010", "an inactive employee cannot create requests")
	case errors.Is(err, requestdomain.ErrDefinitionUnusable):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_NOT_ACTIVE", "no active Leave workflow version")
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
