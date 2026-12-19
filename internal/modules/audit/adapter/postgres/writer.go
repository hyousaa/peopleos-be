package postgres

import (
	"context"
	"encoding/json"
	"net"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

type Writer struct {
	clock   clock.Clock
	emitter telemetry.Emitter
}

func NewWriter(clk clock.Clock, emitters ...telemetry.Emitter) *Writer {
	w := &Writer{clock: clk}
	if len(emitters) > 0 {
		w.emitter = emitters[0]
	}
	return w
}

func (w *Writer) Write(ctx context.Context, q database.Querier, event domain.Event) error {
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = w.clock.Now()
	}
	// Postgres stores microseconds; hash the stored precision so verification matches.
	occurredAt = occurredAt.Truncate(time.Microsecond).UTC()
	before, err := marshal(event.Before)
	if err != nil {
		return err
	}
	after, err := marshal(event.After)
	if err != nil {
		return err
	}

	// Serialise chain appends per tenant inside the caller's transaction.
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, event.TenantID.String()); err != nil {
		return err
	}
	var previous string
	err = q.QueryRow(ctx, `
		SELECT entry_hash FROM audit_logs
		WHERE tenant_id = $1 AND entry_hash IS NOT NULL
		ORDER BY chain_seq DESC LIMIT 1
	`, event.TenantID).Scan(&previous)
	if err != nil && !database.IsNoRows(err) {
		return err
	}

	id := ids.New()
	canonical, err := canonicalBytes(id.String(), event, occurredAt, before, after)
	if err != nil {
		return err
	}
	entryHash := domain.Digest(previous, canonical)

	if w.emitter != nil {
		w.emitter.Emit(ctx, "audit_event_written", map[string]any{
			"action": event.Action, "entity_type": event.EntityType,
		})
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_logs (id, tenant_id, occurred_at, actor_user_id, action, entity_type, entity_id, before_value, after_value, request_id, ip, prev_hash, entry_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, id, event.TenantID, occurredAt, event.ActorUserID, event.Action, event.EntityType, event.EntityID, before, after,
		nullableString(event.RequestID), event.IP, nullableHash(previous), entryHash)
	return err
}

func canonicalBytes(id string, event domain.Event, occurredAt time.Time, before, after []byte) ([]byte, error) {
	actor := uuidString(event.ActorUserID)
	entity := uuidString(event.EntityID)
	requestID := optionalString(event.RequestID)
	ip := optionalString(ipString(event.IP))
	return domain.CanonicalEntry(
		id, event.TenantID.String(), occurredAt.UTC().Format(time.RFC3339Nano),
		actor, event.Action, event.EntityType, entity,
		canonicalJSON(before), canonicalJSON(after), requestID, ip,
	)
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

func nullableHash(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func uuidString(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	value := id.String()
	return &value
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func canonicalJSON(value []byte) *string {
	if value == nil {
		return nil
	}
	var decoded any
	if err := json.Unmarshal(value, &decoded); err != nil {
		text := string(value)
		return &text
	}
	normalised, err := json.Marshal(decoded)
	if err != nil {
		return nil
	}
	text := string(normalised)
	return &text
}

func ipString(ip net.IP) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}
