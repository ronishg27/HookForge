package apikey

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupAPIKeyRepository(t *testing.T) (*PostgresRepository, uuid.UUID) {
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

	tenantID := uuid.New()

	_, err = pool.Exec(
		context.Background(),
		"INSERT INTO tenants (id, name) VALUES ($1, $2)",
		tenantID,
		"API Key Test Tenant",
	)
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	t.Cleanup(func() {
		_, err := pool.Exec(
			context.Background(),
			"DELETE FROM tenants WHERE id = $1",
			tenantID,
		)
		if err != nil {
			t.Errorf("cleanup test tenant: %v", err)
		}
	})

	return NewPostgresRepository(pool), tenantID
}

func newTestAPIKey(tenantID uuid.UUID) *APIKey {
	return &APIKey{
		ID:        uuid.New(),
		TenantID:  tenantID,
		Name:      "Test API Key",
		KeyPrefix: "hf_live_test",
		KeyHash:   uuid.NewString(),
	}
}

func TestPostgresRepository_Create(t *testing.T) {
	repo, tenantID := setupAPIKeyRepository(t)
	ctx := context.Background()

	key := newTestAPIKey(tenantID)

	if err := repo.Create(ctx, key); err != nil {
		t.Fatalf("create API key: %v", err)
	}

	if key.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be populated")
	}

	got, err := repo.GetByHash(ctx, key.KeyHash)
	if err != nil {
		t.Fatalf("get created API key: %v", err)
	}

	if got.ID != key.ID {
		t.Errorf("expected ID %s, got %s", key.ID, got.ID)
	}
}

func TestPostgresRepository_GetByHash_NotFound(t *testing.T) {
	repo, _ := setupAPIKeyRepository(t)

	_, err := repo.GetByHash(
		context.Background(),
		uuid.NewString(),
	)

	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_ListByTenantID(t *testing.T) {
	repo, tenantID := setupAPIKeyRepository(t)
	ctx := context.Background()

	first := newTestAPIKey(tenantID)
	second := newTestAPIKey(tenantID)

	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("create first API key: %v", err)
	}

	if err := repo.Create(ctx, second); err != nil {
		t.Fatalf("create second API key: %v", err)
	}

	keys, err := repo.ListByTenantID(ctx, tenantID)
	if err != nil {
		t.Fatalf("list API keys: %v", err)
	}

	if len(keys) != 2 {
		t.Fatalf("expected 2 API keys, got %d", len(keys))
	}

	for _, key := range keys {
		if key.TenantID != tenantID {
			t.Errorf("unexpected tenant ID %s", key.TenantID)
		}
	}
}

func TestPostgresRepository_Revoke(t *testing.T) {
	repo, tenantID := setupAPIKeyRepository(t)
	ctx := context.Background()

	key := newTestAPIKey(tenantID)

	if err := repo.Create(ctx, key); err != nil {
		t.Fatalf("create API key: %v", err)
	}

	if err := repo.Revoke(ctx, tenantID, key.ID); err != nil {
		t.Fatalf("revoke API key: %v", err)
	}

	got, err := repo.GetByHash(ctx, key.KeyHash)
	if err != nil {
		t.Fatalf("get revoked API key: %v", err)
	}

	if got.RevokedAt == nil {
		t.Fatal("expected RevokedAt to be populated")
	}

	originalRevokedAt := *got.RevokedAt

	if err := repo.Revoke(ctx, tenantID, key.ID); err != nil {
		t.Fatalf("revoke API key again: %v", err)
	}

	got, err = repo.GetByHash(ctx, key.KeyHash)
	if err != nil {
		t.Fatalf("get API key after repeated revocation: %v", err)
	}

	if !got.RevokedAt.Equal(originalRevokedAt) {
		t.Error("repeated revocation should preserve the original timestamp")
	}
}

func TestPostgresRepository_Revoke_WrongTenant(t *testing.T) {
	repo, tenantID := setupAPIKeyRepository(t)
	ctx := context.Background()

	key := newTestAPIKey(tenantID)

	if err := repo.Create(ctx, key); err != nil {
		t.Fatalf("create API key: %v", err)
	}

	err := repo.Revoke(ctx, uuid.New(), key.ID)
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	got, err := repo.GetByHash(ctx, key.KeyHash)
	if err != nil {
		t.Fatalf("get API key: %v", err)
	}

	if got.RevokedAt != nil {
		t.Error("API key should not have been revoked")
	}
}

func TestPostgresRepository_UpdateLastUsed(t *testing.T) {
	repo, tenantID := setupAPIKeyRepository(t)
	ctx := context.Background()

	key := newTestAPIKey(tenantID)

	if err := repo.Create(ctx, key); err != nil {
		t.Fatalf("create API key: %v", err)
	}

	if err := repo.UpdateLastUsed(ctx, key.ID); err != nil {
		t.Fatalf("update last used: %v", err)
	}

	got, err := repo.GetByHash(ctx, key.KeyHash)
	if err != nil {
		t.Fatalf("get API key: %v", err)
	}

	if got.LastUsedAt == nil {
		t.Fatal("expected LastUsedAt to be populated")
	}
}

func TestPostgresRepository_UpdateLastUsed_NotFound(t *testing.T) {
	repo, _ := setupAPIKeyRepository(t)

	err := repo.UpdateLastUsed(context.Background(), uuid.New())
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_Revoke_NotFound(t *testing.T) {
	repo, tenantID := setupAPIKeyRepository(t)

	err := repo.Revoke(context.Background(), tenantID, uuid.New())
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}
