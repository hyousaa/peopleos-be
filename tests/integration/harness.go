package integration

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/migrations"
)

const defaultDBURL = "postgres://peopleos:peopleos_dev@localhost:5432/peopleos_test?sslmode=disable"

type Harness struct {
	Pool  *pgxpool.Pool
	DBURL string
}

func ResetDatabase(pool *pgxpool.Pool) error {
	if err := migrations.Reset(pool); err != nil {
		return err
	}
	return migrations.Up(pool)
}

func TestDBURL() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	return defaultDBURL
}

func New(t *testing.T) *Harness {
	t.Helper()
	return NewWithDBURL(t, TestDBURL())
}

func NewWithDBURL(t *testing.T, dbURL string) *Harness {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test")
	}
	pool, err := database.Open(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrations.Reset(pool); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(pool); err != nil {
		t.Fatal(err)
	}
	return &Harness{Pool: pool, DBURL: dbURL}
}

func (h *Harness) Reset(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	rows, err := h.Pool.Query(ctx, `
		SELECT tablename FROM pg_tables
		WHERE schemaname = 'public'
		  AND tablename NOT IN ('goose_db_version', 'permissions')
	`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(tables) == 0 {
		return
	}
	statement := "TRUNCATE TABLE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE"
	if _, err := h.Pool.Exec(ctx, statement); err != nil {
		t.Fatal(err)
	}
}
