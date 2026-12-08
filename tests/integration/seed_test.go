package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDemoSeedIsIdempotent(t *testing.T) {
	h := New(t)
	h.Reset(t)
	ctx := context.Background()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(cwd, "..", ".."))
	for i := 0; i < 2; i++ {
		cmd := exec.Command("go", "run", "./cmd/seed")
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "DATABASE_URL="+h.DBURL, "SEED_PASSWORD=fixture-password-123")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("seed run %d: %v\n%s", i+1, err, out)
		}
	}

	assertCount(t, ctx, h, `SELECT count(*) FROM tenants`, 2)
	assertCount(t, ctx, h, `SELECT count(*) FROM roles`, 10)
	assertCount(t, ctx, h, `SELECT count(*) FROM users`, 6)
	assertCount(t, ctx, h, `SELECT count(*) FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE name = 'System Administrator')`, 68)
}

func assertCount(t *testing.T, ctx context.Context, h *Harness, query string, want int) {
	t.Helper()
	var got int
	if err := h.Pool.QueryRow(ctx, query).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s = %d, want %d", query, got, want)
	}
}
