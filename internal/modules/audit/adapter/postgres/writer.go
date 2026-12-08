package postgres

import (
	"context"
	"encoding/json"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

type Writer struct {
	clock clock.Clock
}

func NewWriter(clk clock.Clock) *Writer {
	return &Writer{clock: clk}
}

func (w *Writer) Write(ctx context.Context, q database.Querier, event domain.Event) error {
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = w.clock.Now()
	}
	before, err := marshal(event.Before)
	if err != nil {
		return err
	}
	after, err := marshal(event.After)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_logs (id, tenant_id, occurred_at, actor_user_id, action, entity_type, entity_id, before_value, after_value, request_id, ip)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, ids.New(), event.TenantID, occurredAt, event.ActorUserID, event.Action, event.EntityType, event.EntityID, before, after, nullableString(event.RequestID), event.IP)
	return err
}

func marshal(value any) ([]byte, error) {
	if value == nil {
		return nil, nil
	}
	return json.Marshal(value)
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
