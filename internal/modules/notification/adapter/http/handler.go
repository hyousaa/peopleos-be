package httpadapter

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/notification/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/notification/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	notifications *usecase.Service
	db            database.Querier
}

func NewHandler(notifications *usecase.Service, db database.Querier) *Handler {
	return &Handler{notifications: notifications, db: db}
}

func (h *Handler) List(c *gin.Context) {
	page, perPage := 1, 20
	if raw := c.Query("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_PAGINATION", "page must be a positive integer")
			return
		}
		page = value
	}
	if raw := c.Query("per_page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_PAGINATION", "per_page must be between 1 and 100")
			return
		}
		perPage = value
	}
	principal, _ := requestctx.Get(c.Request.Context())
	items, total, err := h.notifications.List(c.Request.Context(), h.db, principal.TenantID, principal.UserID, page, perPage)
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	data := make([]NotificationDTO, 0, len(items))
	for _, item := range items {
		data = append(data, notificationDTO(item))
	}
	c.JSON(http.StatusOK, ListResponse{Data: data, Meta: Meta{Page: page, PerPage: perPage, Total: total}})
}

func (h *Handler) MarkRead(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid notification id")
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	err = h.notifications.MarkRead(c.Request.Context(), h.db, principal.TenantID, principal.UserID, id)
	switch {
	case errors.Is(err, domain.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "notification belongs to another user")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(c, http.StatusNotFound, "NOTIFICATION_NOT_FOUND", "notification not found")
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
	default:
		c.Status(http.StatusNoContent)
	}
}
