package postgres

import (
	"bytes"
	"context"
	"encoding/csv"
	"net"
	"time"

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
		SELECT id, actor_user_id, action, entity_type, entity_id, before_value, after_value, request_id, host(ip), occurred_at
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

func (r *Reader) Verify(ctx context.Context, q database.Querier, tenantID uuid.UUID, from, to *string) (int, int, *uuid.UUID, error) {
	var unchained int
	if err := q.QueryRow(ctx, `
		SELECT count(*) FROM audit_logs
		WHERE tenant_id = $1 AND entry_hash IS NULL
		  AND ($2::timestamptz IS NULL OR occurred_at >= $2)
		  AND ($3::timestamptz IS NULL OR occurred_at <= $3)
	`, tenantID, from, to).Scan(&unchained); err != nil {
		return 0, 0, nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT id, actor_user_id, action, entity_type, entity_id, before_value, after_value, request_id, host(ip), occurred_at, prev_hash, entry_hash
		FROM audit_logs
		WHERE tenant_id = $1 AND entry_hash IS NOT NULL
		  AND ($2::timestamptz IS NULL OR occurred_at >= $2)
		  AND ($3::timestamptz IS NULL OR occurred_at <= $3)
		ORDER BY chain_seq
	`, tenantID, from, to)
	if err != nil {
		return 0, unchained, nil, err
	}
	defer rows.Close()

	previous := ""
	checked := 0
	for rows.Next() {
		var row domain.EventRow
		var prev *string
		var entry string
		if err := rows.Scan(&row.ID, &row.ActorUserID, &row.Action, &row.EntityType, &row.EntityID,
			&row.Before, &row.After, &row.RequestID, &row.IP, &row.OccurredAt, &prev, &entry); err != nil {
			return checked, unchained, nil, err
		}
		expectedPrev := ""
		if prev != nil {
			expectedPrev = *prev
		}
		if expectedPrev != previous {
			return checked, unchained, &row.ID, nil
		}
		canonical, err := canonicalBytes(row.ID.String(), domain.Event{
			TenantID: tenantID, Action: row.Action, EntityType: row.EntityType,
			ActorUserID: row.ActorUserID, EntityID: row.EntityID,
			RequestID: stringValue(row.RequestID), IP: parseIP(row.IP),
		}, row.OccurredAt, row.Before, row.After)
		if err != nil {
			return checked, unchained, nil, err
		}
		if domain.Digest(previous, canonical) != entry {
			return checked, unchained, &row.ID, nil
		}
		previous = entry
		checked++
	}
	return checked, unchained, nil, rows.Err()
}

func (r *Reader) Export(ctx context.Context, q database.Querier, tenantID uuid.UUID, filter port.Filter) ([]byte, error) {
	rows, err := q.Query(ctx, `
		SELECT id, actor_user_id, action, entity_type, entity_id, before_value, after_value, request_id, host(ip), occurred_at, prev_hash, entry_hash
		FROM audit_logs
		WHERE tenant_id = $1
		  AND ($2::uuid IS NULL OR actor_user_id = $2)
		  AND ($3 = '' OR action = $3)
		  AND ($4 = '' OR entity_type = $4)
		  AND ($5::uuid IS NULL OR entity_id = $5)
		  AND ($6::timestamptz IS NULL OR occurred_at >= $6)
		  AND ($7::timestamptz IS NULL OR occurred_at <= $7)
		ORDER BY chain_seq
	`, tenantID, filter.ActorUserID, filter.Action, filter.EntityType, filter.EntityID, filter.From, filter.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	_ = writer.Write([]string{"id", "occurred_at", "actor_user_id", "action", "entity_type", "entity_id", "before", "after", "request_id", "ip", "prev_hash", "entry_hash"})
	for rows.Next() {
		var row domain.EventRow
		var prev, entry *string
		if err := rows.Scan(&row.ID, &row.ActorUserID, &row.Action, &row.EntityType, &row.EntityID,
			&row.Before, &row.After, &row.RequestID, &row.IP, &row.OccurredAt, &prev, &entry); err != nil {
			return nil, err
		}
		_ = writer.Write([]string{
			row.ID.String(), row.OccurredAt.UTC().Format(time.RFC3339Nano), derefUUID(row.ActorUserID),
			row.Action, row.EntityType, derefUUID(row.EntityID), string(row.Before), string(row.After),
			stringValue(row.RequestID), stringValue(row.IP), derefString(prev), derefString(entry),
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), rows.Err()
}

func derefUUID(value *uuid.UUID) string {
	if value == nil {
		return ""
	}
	return value.String()
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func stringValue(value *string) string {
	return derefString(value)
}

func parseIP(value *string) net.IP {
	if value == nil {
		return nil
	}
	return net.ParseIP(*value)
}
