package tenant

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTenantRepository(t *testing.T) *PostgresRepository {
	t.Helper()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("connect to database: %v", err)
	}

	t.Cleanup(pool.Close)

	return NewPostgresRepository(pool)
}

func TestPostgresRepository_Create(t *testing.T) {
	repo := setupTenantRepository(t)
	ctx := context.Background()

	tenant := &Tenant{
		ID:   uuid.New(),
		Name: "Test Tenant",
	}

	if err := repo.Create(ctx, tenant); err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM tenants WHERE id = $1",
			tenant.ID,
		)
		if err != nil {
			t.Errorf("cleanup tenant: %v", err)
		}
	})

	if tenant.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be populated")
	}

	if tenant.UpdatedAt.IsZero() {
		t.Error("expected UpdatedAt to be populated")
	}
}

func TestPostgresRepository_GetByID(t *testing.T) {
	repo := setupTenantRepository(t)
	ctx := context.Background()

	original := &Tenant{
		ID:   uuid.New(),
		Name: "Retrieval Test Tenant",
	}

	if err := repo.Create(ctx, original); err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM tenants WHERE id = $1",
			original.ID,
		)
		if err != nil {
			t.Errorf("cleanup tenant: %v", err)
		}
	})

	got, err := repo.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatalf("get tenant: %v", err)
	}

	if got.ID != original.ID {
		t.Errorf("expected ID %s, got %s", original.ID, got.ID)
	}

	if got.Name != original.Name {
		t.Errorf("expected name %q, got %q", original.Name, got.Name)
	}

	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Error("expected timestamps to be populated")
	}
}

func TestPostgresRepository_GetByID_NotFound(t *testing.T) {
	repo := setupTenantRepository(t)

	_, err := repo.GetByID(context.Background(), uuid.New())
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}
