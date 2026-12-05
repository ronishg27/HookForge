package event

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupEventRepository(
	t *testing.T,
) (context.Context, pgx.Tx, *PostgresRepository, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	tx := testsupport.BeginTx(t, pool)

	ctx := context.Background()
	tenantID := createEventTestTenant(t, ctx, tx)
	repo := NewPostgresRepository(tx)

	return ctx, tx, repo, tenantID
}

func createEventTestTenant(
	t *testing.T,
	ctx context.Context,
	tx pgx.Tx,
) uuid.UUID {
	t.Helper()

	tenantID := uuid.New()

	_, err := tx.Exec(ctx, `
		INSERT INTO tenants (id, name)
		VALUES ($1, $2)
	`, tenantID, "Event Test Tenant")
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	return tenantID
}

func newTestEvent(tenantID uuid.UUID) *Event {
	idempotencyKey := "order-123-created"

	return &Event{
		ID:             uuid.New(),
		TenantID:       tenantID,
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123","amount":2500}`),
		IdempotencyKey: &idempotencyKey,
		RequestHash:    []byte("test-request-hash"),
	}
}

func TestPostgresRepository_Create(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	event := newTestEvent(tenantID)

	if err := repo.Create(ctx, event); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if event.CreatedAt.IsZero() {
		t.Fatal("expected CreatedAt to be populated")
	}

	got, err := repo.GetByID(ctx, tenantID, event.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if got.EventType != event.EventType {
		t.Errorf("EventType = %q, want %q", got.EventType, event.EventType)
	}
}

func TestPostgresRepository_GetByID(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	event := newTestEvent(tenantID)

	if err := repo.Create(ctx, event); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := repo.GetByID(ctx, tenantID, event.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if got.ID != event.ID {
		t.Errorf("ID = %v, want %v", got.ID, event.ID)
	}

	if got.TenantID != tenantID {
		t.Errorf("TenantID = %v, want %v", got.TenantID, tenantID)
	}

	if got.EventType != event.EventType {
		t.Errorf("EventType = %q, want %q", got.EventType, event.EventType)
	}

	var gotPayload map[string]any
	var wantPayload map[string]any

	if err := json.Unmarshal(got.Payload, &gotPayload); err != nil {
		t.Fatalf("unmarshal retrieved payload: %v", err)
	}

	if err := json.Unmarshal(event.Payload, &wantPayload); err != nil {
		t.Fatalf("unmarshal expected payload: %v", err)
	}

	if !reflect.DeepEqual(gotPayload, wantPayload) {
		t.Errorf("Payload = %v, want %v", gotPayload, wantPayload)
	}
}

func TestPostgresRepository_GetByID_NotFound(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	_, err := repo.GetByID(ctx, tenantID, uuid.New())

	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_GetByID_WrongTenant(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	event := newTestEvent(tenantID)

	if err := repo.Create(ctx, event); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	_, err := repo.GetByID(ctx, uuid.New(), event.ID)

	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_GetByIdempotencyKey(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	event := newTestEvent(tenantID)

	if err := repo.Create(ctx, event); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := repo.GetByIdempotencyKey(
		ctx,
		tenantID,
		*event.IdempotencyKey,
	)
	if err != nil {
		t.Fatalf("GetByIdempotencyKey() error = %v", err)
	}

	if got.ID != event.ID {
		t.Errorf("ID = %v, want %v", got.ID, event.ID)
	}
}

func TestPostgresRepository_GetByIdempotencyKey_NotFound(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	_, err := repo.GetByIdempotencyKey(
		ctx,
		tenantID,
		"unknown-key",
	)

	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_ListByTenantID(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	first := newTestEvent(tenantID)
	first.EventType = "order.created"

	second := newTestEvent(tenantID)
	second.EventType = "payment.completed"
	secondKey := "payment-456-completed"
	second.IdempotencyKey = &secondKey

	for _, event := range []*Event{first, second} {
		if err := repo.Create(ctx, event); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
	}

	events, err := repo.ListByTenantID(ctx, tenantID)
	if err != nil {
		t.Fatalf("ListByTenantID() error = %v", err)
	}

	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
}

func TestPostgresRepository_ListByTenantID_Empty(t *testing.T) {
	ctx, _, repo, tenantID := setupEventRepository(t)

	events, err := repo.ListByTenantID(ctx, tenantID)
	if err != nil {
		t.Fatalf("ListByTenantID() error = %v", err)
	}

	if events == nil {
		t.Fatal("expected non-nil empty event slice")
	}

	if len(events) != 0 {
		t.Fatalf("expected 0 events, got %d", len(events))
	}
}
