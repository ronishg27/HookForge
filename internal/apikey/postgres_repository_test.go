package apikey

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupAPIKeyRepository(t *testing.T) (*PostgresRepository, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	tx := testsupport.BeginTx(t, pool)

	tenantID := uuid.New()

	_, err := tx.Exec(
		context.Background(),
		"INSERT INTO tenants (id, name) VALUES ($1, $2)",
		tenantID,
		"API Key Test Tenant",
	)
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	return NewPostgresRepository(tx), tenantID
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
	key.Permissions = []Permission{
		PermissionEventsWrite,
		PermissionAPIKeysRead,
	}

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

	if len(got.Permissions) != len(key.Permissions) {
		t.Fatalf(
			"expected %d permissions, got %d",
			len(key.Permissions),
			len(got.Permissions),
		)
	}

	for i, permission := range key.Permissions {
		if got.Permissions[i] != permission {
			t.Errorf(
				"expected permission %q, got %q",
				permission,
				got.Permissions[i],
			)
		}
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

	first.Permissions = []Permission{
		PermissionEventsWrite,
	}

	second.Permissions = []Permission{
		PermissionAPIKeysRead,
		PermissionAPIKeysWrite,
	}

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
