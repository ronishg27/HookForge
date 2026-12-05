package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupIngestionTest(t *testing.T) (
	context.Context,
	*pgxpool.Pool,
	uuid.UUID,
) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	ctx := context.Background()
	tenantID := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name)
		VALUES ($1, $2)
	`, tenantID, "Ingestion Test Tenant")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), `
        DELETE FROM deliveries WHERE tenant_id = $1
    `, tenantID)
		if err != nil {
			t.Errorf("delete test deliveries: %v", err)
			return
		}

		_, err = pool.Exec(context.Background(), `
        DELETE FROM tenants WHERE id = $1
    `, tenantID)
		if err != nil {
			t.Errorf("delete test tenant: %v", err)
		}
	})

	return ctx, pool, tenantID
}

func createTestEndpoint(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID uuid.UUID,
	active bool,
) uuid.UUID {
	t.Helper()

	endpointID := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO webhook_endpoints (
			id, tenant_id, url, description,
			signing_secret_encrypted, is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, endpointID, tenantID, "https://example.com/webhook",
		"Test endpoint", []byte("encrypted-secret"), active)
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	return endpointID
}

func createTestSubscription(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
	eventType string,
) {
	t.Helper()

	_, err := pool.Exec(ctx, `
		INSERT INTO endpoint_subscriptions (
			id, tenant_id, endpoint_id, event_type
		)
		VALUES ($1, $2, $3, $4)
	`, uuid.New(), tenantID, endpointID, eventType)
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}
}

func newTransactionTestEvent(tenantID uuid.UUID) *event.Event {
	key := "transaction-test-event"

	return &event.Event{
		ID:             uuid.New(),
		TenantID:       tenantID,
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123"}`),
		IdempotencyKey: &key,
		RequestHash:    make([]byte, 32),
	}
}

func TestPostgresUnitOfWork_Commit(t *testing.T) {
	ctx, pool, tenantID := setupIngestionTest(t)

	endpointID := createTestEndpoint(t, ctx, pool, tenantID, true)
	createTestSubscription(t, ctx, pool, tenantID, endpointID, "order.created")

	uow := NewPostgresUnitOfWork(pool)
	e := newTransactionTestEvent(tenantID)

	err := uow.WithinTransaction(ctx, func(tx Transaction) error {
		if err := tx.CreateEvent(ctx, e); err != nil {
			return err
		}

		endpointIDs, err := tx.ListSubscribedEndpointIDs(
			ctx, tenantID, e.EventType,
		)
		if err != nil {
			return err
		}

		if len(endpointIDs) != 1 || endpointIDs[0] != endpointID {
			t.Fatalf("endpoint IDs = %v, want [%s]", endpointIDs, endpointID)
		}

		return tx.CreateDeliveries(ctx, tenantID, e.ID, endpointIDs)
	})
	if err != nil {
		t.Fatalf("WithinTransaction() error = %v", err)
	}

	var eventCount, deliveryCount int

	err = pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM events WHERE id = $1),
			(SELECT COUNT(*) FROM deliveries WHERE event_id = $1)
	`, e.ID).Scan(&eventCount, &deliveryCount)
	if err != nil {
		t.Fatalf("query committed records: %v", err)
	}

	if eventCount != 1 {
		t.Errorf("event count = %d, want 1", eventCount)
	}

	if deliveryCount != 1 {
		t.Errorf("delivery count = %d, want 1", deliveryCount)
	}
}

func TestPostgresUnitOfWork_Rollback(t *testing.T) {
	ctx, pool, tenantID := setupIngestionTest(t)

	endpointID := createTestEndpoint(t, ctx, pool, tenantID, true)
	createTestSubscription(t, ctx, pool, tenantID, endpointID, "order.created")

	uow := NewPostgresUnitOfWork(pool)
	e := newTransactionTestEvent(tenantID)

	expectedErr := errors.New("simulated delivery creation failure")

	err := uow.WithinTransaction(ctx, func(tx Transaction) error {
		if err := tx.CreateEvent(ctx, e); err != nil {
			return err
		}

		return expectedErr
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("WithinTransaction() error = %v, want %v", err, expectedErr)
	}

	var eventCount int

	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM events WHERE id = $1
	`, e.ID).Scan(&eventCount)
	if err != nil {
		t.Fatalf("query rolled-back event: %v", err)
	}

	if eventCount != 0 {
		t.Errorf("event count = %d, want 0", eventCount)
	}
}

func TestPostgresTransaction_ListSubscribedEndpointIDs(t *testing.T) {
	ctx, pool, tenantID := setupIngestionTest(t)

	activeSubscribed := createTestEndpoint(t, ctx, pool, tenantID, true)
	inactiveSubscribed := createTestEndpoint(t, ctx, pool, tenantID, false)
	activeUnsubscribed := createTestEndpoint(t, ctx, pool, tenantID, true)

	createTestSubscription(t, ctx, pool, tenantID, activeSubscribed, "order.created")
	createTestSubscription(t, ctx, pool, tenantID, inactiveSubscribed, "order.created")
	createTestSubscription(t, ctx, pool, tenantID, activeUnsubscribed, "payment.completed")

	uow := NewPostgresUnitOfWork(pool)

	var endpointIDs []uuid.UUID

	err := uow.WithinTransaction(ctx, func(tx Transaction) error {
		var err error

		endpointIDs, err = tx.ListSubscribedEndpointIDs(
			ctx, tenantID, "order.created",
		)
		return err
	})
	if err != nil {
		t.Fatalf("WithinTransaction() error = %v", err)
	}

	if len(endpointIDs) != 1 || endpointIDs[0] != activeSubscribed {
		t.Errorf("endpoint IDs = %v, want [%s]", endpointIDs, activeSubscribed)
	}
}

func TestPostgresTransaction_NoMatchingSubscriptions(t *testing.T) {
	ctx, pool, tenantID := setupIngestionTest(t)

	uow := NewPostgresUnitOfWork(pool)

	var endpointIDs []uuid.UUID

	err := uow.WithinTransaction(ctx, func(tx Transaction) error {
		var err error

		endpointIDs, err = tx.ListSubscribedEndpointIDs(
			ctx, tenantID, "order.created",
		)
		return err
	})
	if err != nil {
		t.Fatalf("WithinTransaction() error = %v", err)
	}

	if endpointIDs == nil {
		t.Fatal("endpoint IDs should be a non-nil empty slice")
	}

	if len(endpointIDs) != 0 {
		t.Errorf("endpoint count = %d, want 0", len(endpointIDs))
	}
}

func TestPostgresTransaction_CreateDeliveries_InvalidEndpoint(t *testing.T) {
	ctx, pool, tenantID := setupIngestionTest(t)

	uow := NewPostgresUnitOfWork(pool)
	e := newTransactionTestEvent(tenantID)
	invalidEndpointID := uuid.New()

	err := uow.WithinTransaction(ctx, func(tx Transaction) error {
		if err := tx.CreateEvent(ctx, e); err != nil {
			return err
		}

		return tx.CreateDeliveries(
			ctx,
			tenantID,
			e.ID,
			[]uuid.UUID{invalidEndpointID},
		)
	})

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("error = %v, want foreign key violation", err)
	}

	var eventCount int

	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM events WHERE id = $1
	`, e.ID).Scan(&eventCount)
	if err != nil {
		t.Fatalf("query rolled-back event: %v", err)
	}

	if eventCount != 0 {
		t.Errorf("event count = %d, want 0", eventCount)
	}
}
