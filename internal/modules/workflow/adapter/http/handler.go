package httpadapter

import (
	"errors"
	"net"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/workflow/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	workflows *usecase.Service
	db        database.Querier
}

func NewHandler(workflows *usecase.Service, db database.Querier) *Handler {
	return &Handler{workflows: workflows, db: db}
}

func (h *Handler) Configure(c *gin.Context) {
	var req ConfigureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "name and at least one step are required")
		return
	}
	rules := make([]string, 0, len(req.Steps))
	for _, step := range req.Steps {
		rules = append(rules, step.ApproverRule)
	}
	principal, _ := requestctx.Get(c.Request.Context())
	version, err := h.workflows.Configure(c.Request.Context(), principal.TenantID, principal.UserID, req.Name, rules, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, versionDTO(version))
}

func (h *Handler) Activate(c *gin.Context) {
	definitionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid workflow definition id")
		return
	}
	number, err := strconv.Atoi(c.Param("version"))
	if err != nil || number < 1 {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_VERSION", "version must be a positive integer")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	version, err := h.workflows.Activate(c.Request.Context(), principal.TenantID, principal.UserID, definitionID, number, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, versionDTO(version))
}

func (h *Handler) List(c *gin.Context) {
	principal, _ := requestctx.Get(c.Request.Context())
	definitions, err := h.workflows.List(c.Request.Context(), h.db, principal.TenantID)
	if err != nil {
		writeError(c, err)
		return
	}
	data := make([]DefinitionDTO, 0, len(definitions))
	for _, definition := range definitions {
		data = append(data, definitionDTO(definition))
	}
	c.JSON(http.StatusOK, DefinitionListResponse{Data: data})
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrDefinitionNotFound):
		httpx.WriteError(c, http.StatusNotFound, "WORKFLOW_NOT_FOUND", "workflow definition not found")
	case errors.Is(err, domain.ErrVersionNotFound):
		httpx.WriteError(c, http.StatusNotFound, "WORKFLOW_VERSION_NOT_FOUND", "workflow version not found")
	case errors.Is(err, domain.ErrNoSteps):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_NO_STEPS", "a version needs at least one step")
	case errors.Is(err, domain.ErrInvalidName):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_WORKFLOW_NAME", "name must not be empty")
	case errors.Is(err, domain.ErrRuleInvalid):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_RULE_INVALID", "approver rule must be manager, role:<name> or user:<uuid>")
	case errors.Is(err, domain.ErrRuleUnresolvable):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WORKFLOW_RULE_UNRESOLVED", "approver rule does not resolve in this tenant")
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
