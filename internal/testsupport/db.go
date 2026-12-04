package testsupport

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const connectionTimeout = 5 * time.Second

// OpenPool creates a database pool for an integration test and closes it
// during cleanup. The test is skipped when the database cannot be reached.
func OpenPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	databaseURL := DatabaseURL(t)

	ctx, cancel := context.WithTimeout(context.Background(), connectionTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("database unavailable: %v", err)
	}

	t.Cleanup(pool.Close)

	return pool
}

// BeginTx starts a transaction that is rolled back when the test finishes.
// Cleanup functions run in LIFO order, so the rollback releases the connection
// before the pool is closed.
func BeginTx(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()

	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}

	t.Cleanup(func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback test transaction: %v", err)
		}
	})

	return tx
}
