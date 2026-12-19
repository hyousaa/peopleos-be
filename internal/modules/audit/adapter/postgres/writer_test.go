package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
)

type captureQuerier struct {
	args []any
}

func (q *captureQuerier) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	q.args = args
	return pgconn.CommandTag{}, nil
}

func (q *captureQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("unused")
}

func (q *captureQuerier) QueryRow(context.Context, string, ...any) pgx.Row {
	return emptyRow{}
}

type emptyRow struct{}

func (emptyRow) Scan(...any) error { return pgx.ErrNoRows }

func TestWriterMarshalsPayloads(t *testing.T) {
	q := &captureQuerier{}
	clk := &clock.Fake{NowValue: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
	event := domain.Event{
		TenantID:   [16]byte{1},
		Action:     "auth.login",
		EntityType: "user",
		Before:     map[string]string{"state": "active"},
		After:      map[string]string{"state": "active"},
		RequestID:  "req-1",
	}
	if err := NewWriter(clk).Write(context.Background(), q, event); err != nil {
		t.Fatal(err)
	}
	if len(q.args) != 13 {
		t.Fatalf("args = %d", len(q.args))
	}
	if !q.args[2].(time.Time).Equal(clk.Now()) {
		t.Fatalf("occurred_at = %v", q.args[2])
	}
	if string(q.args[7].([]byte)) != `{"state":"active"}` {
		t.Fatalf("before = %s", q.args[7])
	}
	if q.args[12].(string) == "" {
		t.Fatal("entry hash missing")
	}
}
