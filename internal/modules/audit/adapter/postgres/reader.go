package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Reader struct{}

func NewReader() *Reader {
	return &Reader{}
}

func (r *Reader) List(ctx context.Context, q database.Querier, tenantID uuid.UUID, filter port.Filter) ([]domain.EventRow, int, error) {
	const where = `WHERE tenant_id = $1
		AND ($2::uuid IS NULL OR actor_user_id = $2)
		AND ($3 = '' OR action = $3)
		AND ($4 = '' OR entity_type = $4)
		AND ($5::uuid IS NULL OR entity_id = $5)
		AND ($6::timestamptz IS NULL OR occurred_at >= $6)
		AND ($7::timestamptz IS NULL OR occurred_at <= $7)`

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM audit_logs `+where,
		tenantID, filter.ActorUserID, filter.Action, filter.EntityType, filter.EntityID, filter.From, filter.To).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `
		SELECT id, actor_user_id, action, entity_type, entity_id, before_value, after_value, request_id, ip::text, occurred_at
		FROM audit_logs `+where+`
		ORDER BY occurred_at DESC, id DESC
		LIMIT $8 OFFSET $9`,
		tenantID, filter.ActorUserID, filter.Action, filter.EntityType, filter.EntityID, filter.From, filter.To,
		filter.PerPage, (filter.Page-1)*filter.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var events []domain.EventRow
	for rows.Next() {
		var event domain.EventRow
		if err := rows.Scan(&event.ID, &event.ActorUserID, &event.Action, &event.EntityType, &event.EntityID,
			&event.Before, &event.After, &event.RequestID, &event.IP, &event.OccurredAt); err != nil {
			return nil, 0, err
		}
		events = append(events, event)
	}
	return events, total, rows.Err()
}
