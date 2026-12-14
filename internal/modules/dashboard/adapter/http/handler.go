package httpadapter

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/dashboard/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/dashboard/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	dashboard *usecase.Service
	db        database.Querier
}

func NewHandler(dashboard *usecase.Service, db database.Querier) *Handler {
	return &Handler{dashboard: dashboard, db: db}
}

type SummaryResponse struct {
	Headcount        *int           `json:"headcount,omitempty"`
	DepartmentID     *uuid.UUID     `json:"department_id,omitempty"`
	PendingApprovals *int           `json:"my_pending_approvals,omitempty"`
	RequestsByStatus map[string]int `json:"requests_by_status,omitempty"`
}

func (h *Handler) Summary(c *gin.Context) {
	var departmentID *uuid.UUID
	if raw := c.Query("department_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid department id")
			return
		}
		departmentID = &id
	}
	principal, _ := requestctx.Get(c.Request.Context())
	summary, err := h.dashboard.Summary(c.Request.Context(), h.db, principal.TenantID, principal.UserID, departmentID)
	switch {
	case errors.Is(err, domain.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "no dashboard section is available to this caller")
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	default:
		c.JSON(http.StatusOK, SummaryResponse{
			Headcount: summary.Headcount, DepartmentID: summary.DepartmentID,
			PendingApprovals: summary.PendingApprovals, RequestsByStatus: summary.RequestsByStatus,
		})
	}
}
