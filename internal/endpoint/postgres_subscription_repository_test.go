package endpoint

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupSubscriptionRepository(
	t *testing.T,
) (context.Context, pgx.Tx, *PostgresSubscriptionRepository, uuid.UUID, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	tx := testsupport.BeginTx(t, pool)

	ctx := context.Background()
	tenantID := createTestTenant(t, ctx, tx)

	endpoint := newTestEndpoint(tenantID)
	endpointRepo := NewPostgresRepository(tx)

	if err := endpointRepo.Create(ctx, endpoint); err != nil {
		t.Fatalf("create test endpoint: %v", err)
	}

	repo := NewPostgresSubscriptionRepository(tx, nil)

	return ctx, tx, repo, tenantID, endpoint.ID
}

func TestPostgresSubscriptionRepository_Add(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	subscription := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpointID,
		EventType:  "order.created",
	}

	err := repo.Add(ctx, subscription)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if subscription.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be populated")
	}
}

func TestPostgresSubscriptionRepository_Add_Duplicate(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	subscription := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpointID,
		EventType:  "order.created",
	}

	if err := repo.Add(ctx, subscription); err != nil {
		t.Fatalf("first Add() error = %v", err)
	}

	duplicate := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpointID,
		EventType:  "order.created",
	}

	err := repo.Add(ctx, duplicate)

	if !errors.Is(err, ErrSubscriptionExists) {
		t.Fatalf("expected ErrSubscriptionExists, got %v", err)
	}

}

func TestPostgresSubscriptionRepository_ListByEndpointID(t *testing.T) {
	ctx, tx, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	eventTypes := []string{
		"order.created",
		"order.updated",
	}

	for _, eventType := range eventTypes {
		subscription := &EndpointSubscription{
			ID:         uuid.New(),
			TenantID:   tenantID,
			EndpointID: endpointID,
			EventType:  eventType,
		}

		if err := repo.Add(ctx, subscription); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}

	// Create another tenant and endpoint with its own subscription.
	anotherTenantID := createTestTenant(t, ctx, tx)
	anotherEndpoint := newTestEndpoint(anotherTenantID)

	endpointRepo := NewPostgresRepository(tx)
	if err := endpointRepo.Create(ctx, anotherEndpoint); err != nil {
		t.Fatalf("create another tenant endpoint: %v", err)
	}

	otherSubscription := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   anotherTenantID,
		EndpointID: anotherEndpoint.ID,
		EventType:  "payment.completed",
	}

	if err := repo.Add(ctx, otherSubscription); err != nil {
		t.Fatalf("Add() other tenant subscription: %v", err)
	}

	subscriptions, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(subscriptions) != 2 {
		t.Fatalf("expected 2 subscriptions, got %d", len(subscriptions))
	}

	for _, subscription := range subscriptions {
		if subscription.TenantID != tenantID {
			t.Errorf("unexpected tenant ID %v", subscription.TenantID)
		}

		if subscription.EndpointID != endpointID {
			t.Errorf("unexpected endpoint ID %v", subscription.EndpointID)
		}
	}
}

func TestPostgresSubscriptionRepository_ListByEndpointID_Empty(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	subscriptions, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if subscriptions == nil {
		t.Fatal("expected empty slice, got nil")
	}

	if len(subscriptions) != 0 {
		t.Fatalf("expected 0 subscriptions, got %d", len(subscriptions))
	}
}

func setupReplaceAllRepository(
	t *testing.T,
) (context.Context, *pgxpool.Pool, *PostgresSubscriptionRepository, uuid.UUID, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	ctx := context.Background()

	tenantID := uuid.New()

	_, err := pool.Exec(
		ctx,
		`INSERT INTO tenants (id, name) VALUES ($1, $2)`,
		tenantID,
		"ReplaceAll Test Tenant",
	)
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	// Cleanup runs before the pool is closed.
	t.Cleanup(func() {
		_, err := pool.Exec(
			context.Background(),
			`DELETE FROM tenants WHERE id = $1`,
			tenantID,
		)
		if err != nil {
			t.Errorf("cleanup test tenant: %v", err)
		}
	})

	endpoint := newTestEndpoint(tenantID)
	endpointRepo := NewPostgresRepository(pool)

	if err := endpointRepo.Create(ctx, endpoint); err != nil {
		t.Fatalf("create test endpoint: %v", err)
	}

	repo := NewPostgresSubscriptionRepository(pool, pool)

	return ctx, pool, repo, tenantID, endpoint.ID
}

func TestPostgresSubscriptionRepository_ReplaceAll(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupReplaceAllRepository(t)

	// Create the original subscriptions.
	originalTypes := []string{
		"order.created",
		"order.updated",
	}

	for _, eventType := range originalTypes {
		subscription := &EndpointSubscription{
			ID:         uuid.New(),
			TenantID:   tenantID,
			EndpointID: endpointID,
			EventType:  eventType,
		}

		if err := repo.Add(ctx, subscription); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}

	// Replace them with a new set.
	newTypes := []string{
		"payment.completed",
		"payment.failed",
	}

	err := repo.ReplaceAll(ctx, tenantID, endpointID, newTypes)
	if err != nil {
		t.Fatalf("ReplaceAll() error = %v", err)
	}

	actual, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(actual) != len(newTypes) {
		t.Fatalf("expected %d subscriptions, got %d", len(newTypes), len(actual))
	}

	actualTypes := make(map[string]bool)

	for _, subscription := range actual {
		actualTypes[subscription.EventType] = true
	}

	for _, eventType := range newTypes {
		if !actualTypes[eventType] {
			t.Errorf("expected event type %q in replacement", eventType)
		}
	}

	for _, eventType := range originalTypes {
		if actualTypes[eventType] {
			t.Errorf("old event type %q should have been removed", eventType)
		}
	}
}

func TestPostgresSubscriptionRepository_ReplaceAll_Empty(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupReplaceAllRepository(t)

	subscription := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpointID,
		EventType:  "order.created",
	}

	if err := repo.Add(ctx, subscription); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	err := repo.ReplaceAll(ctx, tenantID, endpointID, []string{})
	if err != nil {
		t.Fatalf("ReplaceAll() error = %v", err)
	}

	actual, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(actual) != 0 {
		t.Fatalf("expected 0 subscriptions, got %d", len(actual))
	}
}

func TestPostgresSubscriptionRepository_ReplaceAll_Rollback(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupReplaceAllRepository(t)

	originalTypes := []string{
		"order.created",
		"order.updated",
	}

	for _, eventType := range originalTypes {
		subscription := &EndpointSubscription{
			ID:         uuid.New(),
			TenantID:   tenantID,
			EndpointID: endpointID,
			EventType:  eventType,
		}

		if err := repo.Add(ctx, subscription); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}

	// The first insertion is valid; the second violates the database constraint.
	err := repo.ReplaceAll(ctx, tenantID, endpointID, []string{
		"payment.completed",
		"",
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	// Verify that the original subscriptions survived the rollback.
	actual, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(actual) != len(originalTypes) {
		t.Fatalf(
			"expected %d original subscriptions after rollback, got %d",
			len(originalTypes),
			len(actual),
		)
	}

	actualTypes := make(map[string]bool)

	for _, subscription := range actual {
		actualTypes[subscription.EventType] = true
	}

	for _, eventType := range originalTypes {
		if !actualTypes[eventType] {
			t.Errorf("original subscription %q was lost after rollback", eventType)
		}
	}

	if actualTypes["payment.completed"] {
		t.Error("partially inserted subscription should not persist")
	}
}

func TestPostgresSubscriptionRepository_ReplaceAll_Duplicate(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupReplaceAllRepository(t)

	original := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpointID,
		EventType:  "order.created",
	}

	if err := repo.Add(ctx, original); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	err := repo.ReplaceAll(ctx, tenantID, endpointID, []string{
		"payment.completed",
		"payment.completed",
	})

	if !errors.Is(err, ErrSubscriptionExists) {
		t.Fatalf("expected ErrSubscriptionExists, got %v", err)
	}

	actual, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(actual) != 1 || actual[0].EventType != "order.created" {
		t.Fatalf("original subscription was not preserved: %+v", actual)
	}
}

func TestPostgresSubscriptionRepository_ReplaceAll_NotFound(t *testing.T) {
	ctx, _, repo, tenantID, _ := setupReplaceAllRepository(t)

	err := repo.ReplaceAll(ctx, tenantID, uuid.New(), []string{
		"order.created",
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresSubscriptionRepository_Remove(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	for _, eventType := range []string{"order.created", "order.updated"} {
		if err := repo.Add(ctx, &EndpointSubscription{
			ID:         uuid.New(),
			TenantID:   tenantID,
			EndpointID: endpointID,
			EventType:  eventType,
		}); err != nil {
			t.Fatalf("Add(%s) error = %v", eventType, err)
		}
	}

	if err := repo.Remove(ctx, tenantID, endpointID, "order.created"); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	subscriptions, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(subscriptions) != 1 {
		t.Fatalf("expected 1 subscription, got %d", len(subscriptions))
	}

	if subscriptions[0].EventType != "order.updated" {
		t.Fatalf("expected remaining subscription to be order.updated, got %q", subscriptions[0].EventType)
	}
}

func TestPostgresSubscriptionRepository_Remove_NotFound(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	err := repo.Remove(ctx, tenantID, endpointID, "order.missing")
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected ErrSubscriptionNotFound, got %v", err)
	}
}

func TestPostgresSubscriptionRepository_Remove_WrongTenant(t *testing.T) {
	ctx, _, repo, tenantID, endpointID := setupSubscriptionRepository(t)

	if err := repo.Add(ctx, &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpointID,
		EventType:  "order.created",
	}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	err := repo.Remove(ctx, uuid.New(), endpointID, "order.created")
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected ErrSubscriptionNotFound, got %v", err)
	}

	subscriptions, err := repo.ListByEndpointID(ctx, tenantID, endpointID)
	if err != nil {
		t.Fatalf("ListByEndpointID() error = %v", err)
	}

	if len(subscriptions) != 1 || subscriptions[0].EventType != "order.created" {
		t.Fatalf("expected original subscription to remain, got %+v", subscriptions)
	}
}
