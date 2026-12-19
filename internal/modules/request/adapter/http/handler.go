package httpadapter

import (
	"errors"
	"net"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	requests *usecase.Service
	db       database.Querier
}

func NewHandler(requests *usecase.Service, db database.Querier) *Handler {
	return &Handler{requests: requests, db: db}
}

func (h *Handler) Submit(c *gin.Context) {
	var req SubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "definition_id and request_type are required")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	instance, err := h.requests.Submit(c.Request.Context(), principal.TenantID, principal.UserID, usecase.SubmitInput{
		DefinitionID: req.DefinitionID,
		RequestType:  req.RequestType,
		SubjectID:    req.SubjectID,
		Payload:      req.Payload,
	}, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, instanceDTO(instance))
}

func (h *Handler) List(c *gin.Context) {
	page, perPage, ok := pagination(c)
	if !ok {
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	instances, total, err := h.requests.List(c.Request.Context(), h.db, principal.TenantID, principal.UserID,
		domain.Filter{Status: c.Query("status"), RequestType: c.Query("request_type"), Page: page, PerPage: perPage})
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]InstanceDTO, 0, len(instances))
	for _, instance := range instances {
		data = append(data, instanceDTO(instance))
	}
	c.JSON(http.StatusOK, InstanceListResponse{Data: data, Meta: Meta{Page: page, PerPage: perPage, Total: total}})
}

func (h *Handler) Detail(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid request id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	instance, transitions, err := h.requests.Get(c.Request.Context(), h.db, principal.TenantID, principal.UserID, id)
	if err != nil {
		writeError(c, err)
		return
	}
	history := make([]TransitionDTO, 0, len(transitions))
	for _, transition := range transitions {
		history = append(history, TransitionDTO{
			Action: transition.Action, ActorUserID: transition.ActorUserID,
			OccurredAt: transition.OccurredAt, After: transition.After,
		})
	}
	c.JSON(http.StatusOK, DetailResponse{Request: instanceDTO(instance), History: history})
}

func (h *Handler) Pending(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	tasks, err := h.requests.Pending(c.Request.Context(), h.db, principal.TenantID, principal.UserID)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]PendingTaskDTO, 0, len(tasks))
	for _, task := range tasks {
		data = append(data, PendingTaskDTO{
			TaskDTO: taskDTO(task.Task), RequestType: task.RequestType,
			Requester: task.Requester, RequesterName: task.RequesterName, Subject: task.Subject, CreatedAt: task.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, PendingListResponse{Data: data})
}

func (h *Handler) Approve(c *gin.Context) {
	var req ApproveRequest
	_ = c.ShouldBindJSON(&req)
	h.decide(c, true, req.Comment)
}

func (h *Handler) Reject(c *gin.Context) {
	var req RejectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "reason is required")
		return
	}
	h.decide(c, false, req.Reason)
}

func (h *Handler) decide(c *gin.Context, approve bool, comment string) {
	taskID, err := uuid.Parse(c.Param("taskId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid task id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	task, instance, err := h.requests.Decide(c.Request.Context(), principal.TenantID, principal.UserID, taskID, approve, comment, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"task": taskDTO(task), "request": instanceDTO(instance)})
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

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "request is outside your scope")
	case errors.Is(err, domain.ErrNotApprover):
		httpx.WriteError(c, http.StatusForbidden, "NOT_ACTIVE_APPROVER", "you are not the active approver")
	case errors.Is(err, domain.ErrInstanceNotFound):
		httpx.WriteError(c, http.StatusNotFound, "REQUEST_NOT_FOUND", "request not found")
	case errors.Is(err, domain.ErrTaskNotFound):
		httpx.WriteError(c, http.StatusNotFound, "TASK_NOT_FOUND", "approval task not found")
	case errors.Is(err, domain.ErrTaskDecided):
		httpx.WriteError(c, http.StatusConflict, "APPROVAL_ALREADY_DECIDED", "this task has already been decided")
	case errors.Is(err, domain.ErrTerminal):
		httpx.WriteError(c, http.StatusConflict, "REQUEST_TERMINAL", "request is already in a terminal state")
	case errors.Is(err, domain.ErrRequesterInactive):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-010", "an inactive employee cannot create requests")
	case errors.Is(err, domain.ErrRequesterMissing):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "REQUESTER_NOT_FOUND", "your account has no employee record")
	case errors.Is(err, domain.ErrApproverUnresolved):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_APPROVER_UNRESOLVED", "the configured approver rule does not resolve")
	case errors.Is(err, domain.ErrSelfApproval):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-018", "self-approval is not allowed")
	case errors.Is(err, domain.ErrDefinitionUnusable):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_NOT_ACTIVE", "workflow definition has no active version")
	case errors.Is(err, domain.ErrPayloadInvalid):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_REQUEST_FIELDS", "request_type, subject and payload do not satisfy the request")
	case errors.Is(err, domain.ErrReasonRequired):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "BR-019", "rejection requires a non-empty reason")
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
