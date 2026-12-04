package endpoint

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupEndpointRepository(
	t *testing.T,
) (context.Context, pgx.Tx, *PostgresRepository, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	tx := testsupport.BeginTx(t, pool)

	ctx := context.Background()

	tenantID := createTestTenant(t, ctx, tx)

	repo := NewPostgresRepository(tx)

	return ctx, tx, repo, tenantID
}

func createTestTenant(
	t *testing.T,
	ctx context.Context,
	tx pgx.Tx,
) uuid.UUID {
	t.Helper()

	tenantID := uuid.New()

	_, err := tx.Exec(
		ctx,
		`INSERT INTO tenants (id, name) VALUES ($1, $2)`,
		tenantID,
		"Endpoint Test Tenant",
	)
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	return tenantID
}

func newTestEndpoint(tenantID uuid.UUID) *WebhookEndpoint {
	return &WebhookEndpoint{
		ID:                     uuid.New(),
		TenantID:               tenantID,
		URL:                    "https://example.com/webhooks",
		Description:            "Integration test endpoint",
		SigningSecretEncrypted: []byte("encrypted-test-secret"),
		IsActive:               true,
	}
}

func TestPostgresRepository_Create(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	endpoint := newTestEndpoint(tenantID)

	err := repo.Create(ctx, endpoint)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if endpoint.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be populated")
	}

	if endpoint.UpdatedAt.IsZero() {
		t.Error("expected UpdatedAt to be populated")
	}

	if endpoint.CreatedAt.Before(endpoint.UpdatedAt) {
		t.Error("CreatedAt should not be before UpdatedAt")
	}
}

func TestPostgresRepository_GetByID(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	expected := newTestEndpoint(tenantID)

	if err := repo.Create(ctx, expected); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	actual, err := repo.GetByID(ctx, tenantID, expected.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if actual.ID != expected.ID {
		t.Errorf("expected ID %v, got %v", expected.ID, actual.ID)
	}

	if actual.TenantID != tenantID {
		t.Errorf("expected tenant ID %v, got %v", tenantID, actual.TenantID)
	}

	if actual.URL != expected.URL {
		t.Errorf("expected URL %q, got %q", expected.URL, actual.URL)
	}

	if actual.Description != expected.Description {
		t.Errorf(
			"expected description %q, got %q",
			expected.Description,
			actual.Description,
		)
	}

	if string(actual.SigningSecretEncrypted) != string(expected.SigningSecretEncrypted) {
		t.Error("signing secret was not persisted correctly")
	}

	if actual.IsActive != expected.IsActive {
		t.Error("unexpected endpoint activation state")
	}
}

func TestPostgresRepository_GetByID_NotFound(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	_, err := repo.GetByID(ctx, tenantID, uuid.New())

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_GetByID_WrongTenant(t *testing.T) {
	ctx, tx, repo, tenantID := setupEndpointRepository(t)

	endpoint := newTestEndpoint(tenantID)

	if err := repo.Create(ctx, endpoint); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	anotherTenantID := createTestTenant(t, ctx, tx)

	_, err := repo.GetByID(ctx, anotherTenantID, endpoint.ID)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_ListByTenantID(t *testing.T) {
	ctx, tx, repo, tenantID := setupEndpointRepository(t)

	first := newTestEndpoint(tenantID)
	second := newTestEndpoint(tenantID)

	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("Create() first endpoint: %v", err)
	}

	if err := repo.Create(ctx, second); err != nil {
		t.Fatalf("Create() second endpoint: %v", err)
	}

	anotherTenantID := createTestTenant(t, ctx, tx)
	otherTenantEndpoint := newTestEndpoint(anotherTenantID)

	if err := repo.Create(ctx, otherTenantEndpoint); err != nil {
		t.Fatalf("Create() other tenant endpoint: %v", err)
	}

	endpoints, err := repo.ListByTenantID(ctx, tenantID)
	if err != nil {
		t.Fatalf("ListByTenantID() error = %v", err)
	}

	if len(endpoints) != 2 {
		t.Fatalf("expected 2 endpoints, got %d", len(endpoints))
	}

	for _, endpoint := range endpoints {
		if endpoint.TenantID != tenantID {
			t.Errorf("unexpected tenant ID %v", endpoint.TenantID)
		}
	}
}

func TestPostgresRepository_ListByTenantID_Empty(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	endpoints, err := repo.ListByTenantID(ctx, tenantID)
	if err != nil {
		t.Fatalf("ListByTenantID() error = %v", err)
	}

	if endpoints == nil {
		t.Fatal("expected empty slice, got nil")
	}

	if len(endpoints) != 0 {
		t.Fatalf("expected 0 endpoints, got %d", len(endpoints))
	}
}

func TestPostgresRepository_Update(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	endpoint := newTestEndpoint(tenantID)

	if err := repo.Create(ctx, endpoint); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	originalSecret := string(endpoint.SigningSecretEncrypted)

	endpoint.URL = "https://updated.example.com/webhooks"
	endpoint.Description = "Updated endpoint description"

	err := repo.Update(ctx, endpoint)
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	actual, err := repo.GetByID(ctx, tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if actual.URL != endpoint.URL {
		t.Errorf("expected URL %q, got %q", endpoint.URL, actual.URL)
	}

	if actual.Description != endpoint.Description {
		t.Errorf("expected description %q, got %q",
			endpoint.Description, actual.Description)
	}

	if string(actual.SigningSecretEncrypted) != originalSecret {
		t.Error("Update() unexpectedly modified the signing secret")
	}
}

func TestPostgresRepository_Update_NotFound(t *testing.T) {
	_, _, repo, tenantID := setupEndpointRepository(t)

	endpoint := newTestEndpoint(tenantID)

	err := repo.Update(context.Background(), endpoint)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_Deactivate(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	endpoint := newTestEndpoint(tenantID)

	if err := repo.Create(ctx, endpoint); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err := repo.Deactivate(ctx, tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("Deactivate() error = %v", err)
	}

	actual, err := repo.GetByID(ctx, tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if actual.IsActive {
		t.Error("expected endpoint to be inactive")
	}

	if actual.UpdatedAt.Before(endpoint.UpdatedAt) {
		t.Error("expected UpdatedAt to be updated")
	}
}

func TestPostgresRepository_Deactivate_WrongTenant(t *testing.T) {
	ctx, tx, repo, tenantID := setupEndpointRepository(t)

	endpoint := newTestEndpoint(tenantID)

	if err := repo.Create(ctx, endpoint); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	anotherTenantID := createTestTenant(t, ctx, tx)

	err := repo.Deactivate(ctx, anotherTenantID, endpoint.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	actual, err := repo.GetByID(ctx, tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if !actual.IsActive {
		t.Error("endpoint belonging to original tenant should remain active")
	}
}

func TestPostgresRepository_Deactivate_NotFound(t *testing.T) {
	ctx, _, repo, tenantID := setupEndpointRepository(t)

	err := repo.Deactivate(ctx, tenantID, uuid.New())

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
