package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(Querier) error) error
}

type transactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) Transactor {
	return transactor{pool: pool}
}

func (t transactor) WithinTx(ctx context.Context, fn func(Querier) error) error {
	return WithTx(ctx, t.pool, func(tx pgx.Tx) error {
		return fn(tx)
	})
}
