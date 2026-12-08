package integration

import (
	"context"
	"testing"

	"github.com/hyousaa/peopleos-be/migrations"
)

func TestMigrateUpIsRepeatable(t *testing.T) {
	h := New(t)
	if err := migrations.Up(h.Pool); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(h.Pool); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var version int64
	if err := h.Pool.QueryRow(context.Background(), `SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version < 1 {
		t.Fatalf("no migration applied: version = %d", version)
	}
	var applied int
	if err := h.Pool.QueryRow(context.Background(), `SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id = $1`, version).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Fatalf("version %d applied %d times", version, applied)
	}
}
