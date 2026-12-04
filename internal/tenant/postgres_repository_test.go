package tenant

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupTenantRepository(t *testing.T) *PostgresRepository {
	t.Helper()

	pool := testsupport.OpenPool(t)
	tx := testsupport.BeginTx(t, pool)

	return NewPostgresRepository(tx)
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
