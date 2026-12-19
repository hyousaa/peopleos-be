package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

func TestAuditChainDetectsTampering(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "chain tenant")
	writer := auditpostgres.NewWriter(clock.Real{})

	ids := []uuid.UUID{}
	if err := database.WithTx(ctx, h.Pool, func(tx pgx.Tx) error {
		for _, action := range []string{"employee.created", "employee.updated"} {
			entity := uuid.New()
			ids = append(ids, entity)
			if err := writer.Write(ctx, tx, auditdomain.Event{
				TenantID: tenant, Action: action, EntityType: "employee", EntityID: &entity,
				After: map[string]any{"value": action},
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	reader := auditpostgres.NewReader()
	checked, unchained, broken, err := reader.Verify(ctx, h.Pool, tenant, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 2 || unchained != 0 || broken != nil {
		t.Fatalf("checked = %d unchained = %d broken = %v", checked, unchained, broken)
	}

	rows, err := h.Pool.Query(ctx, `SELECT id, prev_hash, entry_hash FROM audit_logs WHERE tenant_id = $1 ORDER BY chain_seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var second uuid.UUID
	var secondPrev, secondEntry string
	index := 0
	for rows.Next() {
		var id uuid.UUID
		var prev, entry *string
		if err := rows.Scan(&id, &prev, &entry); err != nil {
			t.Fatal(err)
		}
		if index == 1 {
			second = id
			secondPrev = *prev
			secondEntry = *entry
		}
		index++
	}
	rows.Close()
	if secondPrev == "" || secondEntry == "" {
		t.Fatal("chain hashes missing")
	}

	if _, err := h.Pool.Exec(ctx, `UPDATE audit_logs SET after_value = '{"value":"tampered"}'::jsonb WHERE id = $1`, second); err != nil {
		t.Fatal(err)
	}
	checked, _, broken, err = reader.Verify(ctx, h.Pool, tenant, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 1 || broken == nil || *broken != second {
		t.Fatalf("tamper not detected: checked=%d unchained=%d broken=%v", checked, unchained, broken)
	}

	legacyTenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, legacyTenant, "legacy tenant")
	if _, err := h.Pool.Exec(ctx, `INSERT INTO audit_logs (id, tenant_id, action, entity_type) VALUES ($1, $2, 'legacy.event', 'employee')`, uuid.New(), legacyTenant); err != nil {
		t.Fatal(err)
	}
	checked, unchained, broken, err = reader.Verify(ctx, h.Pool, legacyTenant, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 0 || unchained != 1 || broken != nil {
		t.Fatalf("unchained reporting: checked=%d unchained=%d broken=%v", checked, unchained, broken)
	}
}

func TestAuditExportChecksum(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()
	tenant := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, "export tenant")
	writer := auditpostgres.NewWriter(clock.Real{})
	if err := database.WithTx(ctx, h.Pool, func(tx pgx.Tx) error {
		entity := uuid.New()
		return writer.Write(ctx, tx, auditdomain.Event{
			TenantID: tenant, Action: "role.updated", EntityType: "role", EntityID: &entity,
		})
	}); err != nil {
		t.Fatal(err)
	}

	reader := auditpostgres.NewReader()
	body, err := reader.Export(ctx, h.Pool, tenant, auditport.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Fatal("empty export")
	}
	sum := sha256.Sum256(body)
	if len(hex.EncodeToString(sum[:])) != 64 {
		t.Fatal("checksum shape")
	}

	other := uuid.New()
	mustExec(t, h, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, other, "other")
	otherBody, err := reader.Export(ctx, h.Pool, other, auditport.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if string(otherBody) == string(body) {
		t.Fatal("tenant export leaked another chain")
	}
}
