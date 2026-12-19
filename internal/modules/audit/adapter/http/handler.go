package httpadapter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/audit/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	reader *usecase.Reader
	db     database.Querier
}

func NewHandler(reader *usecase.Reader, db database.Querier) *Handler {
	return &Handler{reader: reader, db: db}
}

type EventDTO struct {
	ID          uuid.UUID       `json:"id"`
	ActorUserID *uuid.UUID      `json:"actor_user_id"`
	Action      string          `json:"action"`
	EntityType  string          `json:"entity_type"`
	EntityID    *uuid.UUID      `json:"entity_id"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
	RequestID   *string         `json:"request_id"`
	IP          *string         `json:"ip"`
	OccurredAt  time.Time       `json:"occurred_at"`
}

type ListResponse struct {
	Data []EventDTO `json:"data"`
	Meta Meta       `json:"meta"`
}

type Meta struct {
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

func (h *Handler) List(c *gin.Context) {
	filter, ok := parseFilter(c)
	if !ok {
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	events, total, err := h.reader.List(c.Request.Context(), h.db, principal.TenantID, principal.UserID, filter)
	switch {
	case errors.Is(err, port.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "audit read requires tenant scope")
		return
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	data := make([]EventDTO, 0, len(events))
	for _, event := range events {
		data = append(data, eventDTO(event))
	}
	c.JSON(http.StatusOK, ListResponse{Data: data, Meta: Meta{Page: filter.Page, PerPage: filter.PerPage, Total: total}})
}

func (h *Handler) Verify(c *gin.Context) {
	from := optionalTime(c, "from")
	to := optionalTime(c, "to")
	principal, _ := requestctx.Get(c.Request.Context())
	checked, unchained, brokenAt, err := h.reader.Verify(c.Request.Context(), h.db, principal.TenantID, principal.UserID, from, to)
	switch {
	case errors.Is(err, port.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "audit read requires tenant scope")
		return
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"checked": checked, "unchained": unchained, "ok": brokenAt == nil, "broken_at": brokenAt})
}

func (h *Handler) Export(c *gin.Context) {
	filter, ok := parseFilter(c)
	if !ok {
		return
	}
	principal, _ := requestctx.Get(c.Request.Context())
	body, err := h.reader.Export(c.Request.Context(), h.db, principal.TenantID, principal.UserID, filter)
	switch {
	case errors.Is(err, port.ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "FORBIDDEN", "audit read requires tenant scope")
		return
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	sum := sha256.Sum256(body)
	c.Header("Content-Disposition", `attachment; filename="audit-log.csv"`)
	c.Header("X-Content-SHA256", hex.EncodeToString(sum[:]))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", body)
}

func optionalTime(c *gin.Context, name string) *string {
	value := c.Query(name)
	if value == "" {
		return nil
	}
	return &value
}

func parseFilter(c *gin.Context) (port.Filter, bool) {
	filter := port.Filter{Action: c.Query("action"), EntityType: c.Query("entity_type"), Page: 1, PerPage: 20}
	if raw := c.Query("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_PAGINATION", "page must be a positive integer")
			return filter, false
		}
		filter.Page = value
	}
	if raw := c.Query("per_page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "INVALID_PAGINATION", "per_page must be between 1 and 100")
			return filter, false
		}
		filter.PerPage = value
	}
	for name, target := range map[string]**uuid.UUID{"actor_user_id": &filter.ActorUserID, "entity_id": &filter.EntityID} {
		if raw := c.Query(name); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "invalid "+name)
				return filter, false
			}
			*target = &id
		}
	}
	for name, target := range map[string]**time.Time{"from": &filter.From, "to": &filter.To} {
		if raw := c.Query(name); raw != "" {
			value, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				httpx.WriteError(c, http.StatusBadRequest, "INVALID_TIME", name+" must be RFC 3339")
				return filter, false
			}
			*target = &value
		}
	}
	return filter, true
}

func eventDTO(event domain.EventRow) EventDTO {
	return EventDTO{
		ID: event.ID, ActorUserID: event.ActorUserID, Action: event.Action, EntityType: event.EntityType,
		EntityID: event.EntityID, Before: event.Before, After: event.After,
		RequestID: event.RequestID, IP: event.IP, OccurredAt: event.OccurredAt,
	}
}
