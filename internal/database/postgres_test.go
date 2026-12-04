package database

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ronishg27/HookForge/internal/testsupport"
)

func TestNewPool_Success(t *testing.T) {
	databaseURL := testsupport.DatabaseURL(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := NewPool(ctx, databaseURL)
	if err != nil {
		if strings.Contains(err.Error(), "parse database configuration") {
			t.Fatalf("NewPool() returned unexpected error: %v", err)
		}
		t.Skipf("database unavailable: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("pool.Ping() returned unexpected error: %v", err)
	}
}

func TestNewPool_InvalidURL(t *testing.T) {
	ctx := context.Background()

	pool, err := NewPool(ctx, "://invalid-database-url")
	if err == nil {
		if pool != nil {
			pool.Close()
		}
		t.Fatal("NewPool() expected an error for invalid URL")
	}

	if !strings.Contains(err.Error(), "parse database configuration") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNewPool_UnavailableDatabase(t *testing.T) {
	ctx := context.Background()

	// Nothing should be listening on this local port.
	databaseURL := "postgres://hookforge:hookforge_dev@127.0.0.1:59999/hookforge?sslmode=disable"

	pool, err := NewPool(ctx, databaseURL)
	if err == nil {
		if pool != nil {
			pool.Close()
		}
		t.Fatal("NewPool() expected an error for unavailable database")
	}

	if !strings.Contains(err.Error(), "ping database") {
		t.Errorf("unexpected error: %v", err)
	}
}
