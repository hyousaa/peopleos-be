package migrations

import (
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func Up(pool *pgxpool.Pool) error {
	return run(func(db *sql.DB) error {
		return goose.Up(db, ".")
	}, pool)
}

func Down(pool *pgxpool.Pool) error {
	return run(func(db *sql.DB) error {
		return goose.Down(db, ".")
	}, pool)
}

func Status(pool *pgxpool.Pool) error {
	return run(func(db *sql.DB) error {
		return goose.Status(db, ".")
	}, pool)
}

func Reset(pool *pgxpool.Pool) error {
	return run(func(db *sql.DB) error {
		if _, err := goose.EnsureDBVersion(db); err != nil {
			return err
		}
		return goose.Reset(db, ".")
	}, pool)
}

func run(fn func(*sql.DB) error, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("nil pool")
	}
	goose.SetBaseFS(FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	db, err := sql.Open("pgx", pool.Config().ConnString())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return fn(db)
}
