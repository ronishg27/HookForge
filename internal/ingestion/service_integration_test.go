package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupIngestionServiceDB(
	t *testing.T,
) (*pgxpool.Pool, context.Context, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	ctx := context.Background()
	tenantID := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name)
		VALUES ($1, $2)
	`, tenantID, "Ingestion Service Test Tenant")
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	t.Cleanup(func() {
		cleanupQueries := []struct {
			name  string
			query string
		}{
			{"deliveries", `DELETE FROM deliveries WHERE tenant_id = $1`},
			{"events", `DELETE FROM events WHERE tenant_id = $1`},
			{"subscriptions", `DELETE FROM endpoint_subscriptions WHERE tenant_id = $1`},
			{"endpoints", `DELETE FROM webhook_endpoints WHERE tenant_id = $1`},
			{"tenant", `DELETE FROM tenants WHERE id = $1`},
		}

		for _, cleanup := range cleanupQueries {
			if _, err := pool.Exec(context.Background(), cleanup.query, tenantID); err != nil {
				t.Errorf("cleanup test %s: %v", cleanup.name, err)
			}
		}
	})

	return pool, ctx, tenantID
}

func createIngestionTestEndpoint(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID uuid.UUID,
) uuid.UUID {
	t.Helper()

	endpointID := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO webhook_endpoints (
			id, tenant_id, url, description,
			signing_secret_encrypted, is_active
		)
		VALUES ($1, $2, $3, $4, $5, TRUE)
	`,
		endpointID,
		tenantID,
		"https://example.com/webhook",
		"Ingestion integration test",
		[]byte("encrypted-test-secret"),
	)
	if err != nil {
		t.Fatalf("create test endpoint: %v", err)
	}

	return endpointID
}

func createIngestionTestSubscription(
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
	`,
		uuid.New(),
		tenantID,
		endpointID,
		eventType,
	)
	if err != nil {
		t.Fatalf("create test subscription: %v", err)
	}
}

func TestPostgresIngestionService_IngestCreatesEventAndDeliveries(t *testing.T) {
	pool, ctx, tenantID := setupIngestionServiceDB(t)

	endpointID := createIngestionTestEndpoint(t, ctx, pool, tenantID)
	createIngestionTestSubscription(t, ctx, pool, tenantID, endpointID, "order.created")

	service := NewService(NewPostgresUnitOfWork(pool))

	result, err := service.IngestEvent(ctx, &IngestEventInput{
		TenantID:  tenantID,
		EventType: "order.created",
		Payload:   json.RawMessage(`{"order_id":"order-123"}`),
	})
	if err != nil {
		t.Fatalf("ingest event: %v", err)
	}

	if result.EventID == uuid.Nil {
		t.Fatal("expected a generated event ID")
	}

	if result.Status != statusAccepted {
		t.Errorf("expected status %q, got %q", statusAccepted, result.Status)
	}

	if result.DeliveriesCreated != 1 {
		t.Errorf("expected 1 delivery, got %d", result.DeliveriesCreated)
	}

	if result.CreatedAt.IsZero() {
		t.Error("expected a non-zero creation timestamp")
	}

	var eventCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM events
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, result.EventID).Scan(&eventCount)
	if err != nil {
		t.Fatalf("count events: %v", err)
	}

	if eventCount != 1 {
		t.Errorf("expected 1 event in database, got %d", eventCount)
	}

	var deliveryCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1 AND event_id = $2
	`, tenantID, result.EventID).Scan(&deliveryCount)
	if err != nil {
		t.Fatalf("count deliveries: %v", err)
	}

	if deliveryCount != 1 {
		t.Errorf("expected 1 delivery in database, got %d", deliveryCount)
	}
}

func TestPostgresIngestionService_Idempotency(t *testing.T) {
	pool, ctx, tenantID := setupIngestionServiceDB(t)

	endpointID := createIngestionTestEndpoint(t, ctx, pool, tenantID)
	createIngestionTestSubscription(t, ctx, pool, tenantID, endpointID, "order.created")

	service := NewService(NewPostgresUnitOfWork(pool))

	input := &IngestEventInput{
		TenantID:       tenantID,
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123"}`),
		IdempotencyKey: "order-123-created",
	}

	firstResult, err := service.IngestEvent(ctx, input)
	if err != nil {
		t.Fatalf("first ingestion: %v", err)
	}

	secondResult, err := service.IngestEvent(ctx, input)
	if err != nil {
		t.Fatalf("duplicate ingestion: %v", err)
	}

	if secondResult.EventID != firstResult.EventID {
		t.Errorf("expected original event ID %s, got %s",
			firstResult.EventID, secondResult.EventID)
	}

	if secondResult.DeliveriesCreated != firstResult.DeliveriesCreated {
		t.Errorf("expected %d deliveries, got %d",
			firstResult.DeliveriesCreated, secondResult.DeliveriesCreated)
	}

	conflictingInput := &IngestEventInput{
		TenantID:       tenantID,
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-456"}`),
		IdempotencyKey: "order-123-created",
	}

	_, err = service.IngestEvent(ctx, conflictingInput)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	var eventCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM events
		WHERE tenant_id = $1
	`, tenantID).Scan(&eventCount)
	if err != nil {
		t.Fatalf("count events: %v", err)
	}

	if eventCount != 1 {
		t.Errorf("expected 1 event, got %d", eventCount)
	}

	var deliveryCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1
	`, tenantID).Scan(&deliveryCount)
	if err != nil {
		t.Fatalf("count deliveries: %v", err)
	}

	if deliveryCount != 1 {
		t.Errorf("expected 1 delivery, got %d", deliveryCount)
	}
}

func TestPostgresIngestionService_ConcurrentIdempotency(t *testing.T) {
	pool, ctx, tenantID := setupIngestionServiceDB(t)

	endpointID := createIngestionTestEndpoint(t, ctx, pool, tenantID)
	createIngestionTestSubscription(t, ctx, pool, tenantID, endpointID, "order.created")

	service := NewService(NewPostgresUnitOfWork(pool))

	const concurrentRequests = 10

	start := make(chan struct{})
	results := make([]*IngestEventResult, concurrentRequests)
	errs := make([]error, concurrentRequests)

	var wg sync.WaitGroup

	for i := 0; i < concurrentRequests; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			// Use a separate input because validateInput normalizes
			// fields by modifying the supplied input.
			input := &IngestEventInput{
				TenantID:       tenantID,
				EventType:      "order.created",
				Payload:        json.RawMessage(`{"order_id":"order-123"}`),
				IdempotencyKey: "order-123-created",
			}

			results[index], errs[index] = service.IngestEvent(ctx, input)
		}(i)
	}

	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("request %d failed: %v", i, err)
		}
	}

	firstResult := results[0]
	if firstResult == nil {
		t.Fatal("expected a non-nil result")
	}

	for i, result := range results {
		if result == nil {
			t.Fatalf("request %d returned a nil result", i)
		}

		if result.EventID != firstResult.EventID {
			t.Errorf(
				"request %d returned event %s; expected %s",
				i,
				result.EventID,
				firstResult.EventID,
			)
		}

		if result.DeliveriesCreated != 1 {
			t.Errorf(
				"request %d expected 1 delivery, got %d",
				i,
				result.DeliveriesCreated,
			)
		}
	}

	var eventCount int
	err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM events
		WHERE tenant_id = $1
		  AND idempotency_key = $2
	`, tenantID, "order-123-created").Scan(&eventCount)
	if err != nil {
		t.Fatalf("count events: %v", err)
	}

	if eventCount != 1 {
		t.Errorf("expected exactly 1 event, got %d", eventCount)
	}

	var deliveryCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1
		  AND event_id = $2
	`, tenantID, firstResult.EventID).Scan(&deliveryCount)
	if err != nil {
		t.Fatalf("count deliveries: %v", err)
	}

	if deliveryCount != 1 {
		t.Errorf("expected exactly 1 delivery, got %d", deliveryCount)
	}
}

func TestPostgresIngestionService_ConcurrentIdempotencyDifferentPayloads(t *testing.T) {
	pool, ctx, tenantID := setupIngestionServiceDB(t)

	endpointID := createIngestionTestEndpoint(t, ctx, pool, tenantID)
	createIngestionTestSubscription(t, ctx, pool, tenantID, endpointID, "order.created")

	service := NewService(NewPostgresUnitOfWork(pool))

	const concurrentRequests = 2

	start := make(chan struct{})
	results := make([]*IngestEventResult, concurrentRequests)
	errs := make([]error, concurrentRequests)

	var wg sync.WaitGroup

	payloads := []string{
		`{"order_id":"order-123","amount":100}`,
		`{"order_id":"order-456","amount":200}`,
	}

	for i := 0; i < concurrentRequests; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			input := &IngestEventInput{
				TenantID:       tenantID,
				EventType:      "order.created",
				Payload:        json.RawMessage(payloads[index]),
				IdempotencyKey: "order-123-created",
			}

			results[index], errs[index] = service.IngestEvent(ctx, input)
		}(i)
	}

	close(start)
	wg.Wait()

	successCount := 0
	conflictCount := 0
	var winningEventID uuid.UUID

	for i := 0; i < concurrentRequests; i++ {
		if errs[i] == nil {
			successCount++
			if results[i] != nil {
				winningEventID = results[i].EventID
			}
		} else if errors.Is(errs[i], ErrIdempotencyConflict) {
			conflictCount++
		} else {
			t.Fatalf("request %d failed with unexpected error: %v", i, errs[i])
		}
	}

	if successCount != 1 {
		t.Fatalf("expected exactly 1 success, got %d", successCount)
	}

	if conflictCount != 1 {
		t.Fatalf("expected exactly 1 conflict, got %d", conflictCount)
	}

	if winningEventID == uuid.Nil {
		t.Fatal("winning event ID should not be nil")
	}

	var eventCount int
	err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM events
		WHERE tenant_id = $1
		  AND idempotency_key = $2
	`, tenantID, "order-123-created").Scan(&eventCount)
	if err != nil {
		t.Fatalf("count events: %v", err)
	}

	if eventCount != 1 {
		t.Errorf("expected exactly 1 event, got %d", eventCount)
	}

	var deliveryCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1
		  AND event_id = $2
	`, tenantID, winningEventID).Scan(&deliveryCount)
	if err != nil {
		t.Fatalf("count deliveries: %v", err)
	}

	if deliveryCount != 1 {
		t.Errorf("expected exactly 1 delivery for winning event, got %d", deliveryCount)
	}

	// Verify the losing event has no deliveries.
	var otherEventID uuid.UUID
	err = pool.QueryRow(ctx, `
		SELECT id
		FROM events
		WHERE tenant_id = $1
		  AND idempotency_key = $2
		  AND id != $3
	`, tenantID, "order-123-created", winningEventID).Scan(&otherEventID)
	if err == nil {
		var otherDeliveryCount int
		err = pool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM deliveries
			WHERE tenant_id = $1
			  AND event_id = $2
		`, tenantID, otherEventID).Scan(&otherDeliveryCount)
		if err != nil {
			t.Fatalf("count deliveries for losing event: %v", err)
		}
		if otherDeliveryCount != 0 {
			t.Errorf("expected 0 deliveries for losing event, got %d", otherDeliveryCount)
		}
	}
}
