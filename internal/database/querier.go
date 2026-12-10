package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the subset of database operations used by repositories. Both
// *pgxpool.Pool and pgx.Tx satisfy it, which lets tests run against a
// transaction that is rolled back when the test finishes.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TxStarter is implemented by types that can begin a transaction.
// *pgxpool.Pool satisfies this; pgx.Tx does not (no nested transactions).
type TxStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}
