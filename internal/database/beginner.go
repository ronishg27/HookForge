package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Beginner represents a database connection capable of starting transactions.
// *pgxpool.Pool satisfies this interface.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}
