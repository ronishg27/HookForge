package delivery

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/testsupport"
)

func setupDeliveryTest(
	t *testing.T,
) (context.Context, *pgxpool.Pool, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	ctx := context.Background()

	tenantID := uuid.New()
	eventID := uuid.New()
	endpointID := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name)
		VALUES ($1, $2)
	`, tenantID, "Delivery Test Tenant")
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO events (id, tenant_id, event_type, payload)
		VALUES ($1, $2, $3, $4)
	`, eventID, tenantID, "order.created", []byte(`{"order_id":"123"}`))
	if err != nil {
		t.Fatalf("create test event: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO webhook_endpoints (
			id, tenant_id, url, description,
			signing_secret_encrypted, is_active
		)
		VALUES ($1, $2, $3, $4, $5, TRUE)
	`,
		endpointID,
		tenantID,
		"https://example.com/webhook",
		"Delivery repository test",
		[]byte("encrypted-test-secret"),
	)
	if err != nil {
		t.Fatalf("create test endpoint: %v", err)
	}

	t.Cleanup(func() {
		queries := []struct {
			name  string
			query string
		}{
			{
				"delivery attempts",
				`DELETE FROM delivery_attempts
         WHERE delivery_id IN (
             SELECT id FROM deliveries WHERE tenant_id = $1
         )`,
			},
			{"deliveries", `DELETE FROM deliveries WHERE tenant_id = $1`},
			{"events", `DELETE FROM events WHERE tenant_id = $1`},
			{"endpoints", `DELETE FROM webhook_endpoints WHERE tenant_id = $1`},
			{"tenant", `DELETE FROM tenants WHERE id = $1`},
		}

		for _, cleanup := range queries {
			if _, err := pool.Exec(context.Background(), cleanup.query, tenantID); err != nil {
				t.Errorf("cleanup %s: %v", cleanup.name, err)
			}
		}
	})

	return ctx, pool, tenantID, eventID, endpointID
}

func newTestDelivery(
	tenantID uuid.UUID,
	eventID uuid.UUID,
	endpointID uuid.UUID,
) *Delivery {
	return &Delivery{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EventID:    eventID,
		EndpointID: endpointID,
	}
}

func TestPostgresRepository_Create(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	if d.Status != StatusPending {
		t.Errorf("expected status %q, got %q", StatusPending, d.Status)
	}

	if d.AttemptCount != 0 {
		t.Errorf("expected 0 attempts, got %d", d.AttemptCount)
	}

	if d.NextAttemptAt.IsZero() {
		t.Error("expected next attempt time to be populated")
	}

	if d.CreatedAt.IsZero() || d.UpdatedAt.IsZero() {
		t.Error("expected creation and update timestamps to be populated")
	}
}

func TestPostgresRepository_GetByID(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	created := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, created); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	got, err := repo.GetByID(ctx, tenantID, created.ID)
	if err != nil {
		t.Fatalf("get delivery: %v", err)
	}

	if got.ID != created.ID {
		t.Errorf("expected ID %s, got %s", created.ID, got.ID)
	}

	if got.TenantID != tenantID {
		t.Errorf("expected tenant ID %s, got %s", tenantID, got.TenantID)
	}

	if got.EventID != eventID {
		t.Errorf("expected event ID %s, got %s", eventID, got.EventID)
	}

	if got.EndpointID != endpointID {
		t.Errorf("expected endpoint ID %s, got %s", endpointID, got.EndpointID)
	}
}

func TestPostgresRepository_GetByID_NotFound(t *testing.T) {
	ctx, pool, tenantID, _, _ := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	_, err := repo.GetByID(ctx, tenantID, uuid.New())

	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_GetByID_WrongTenant(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	_, err := repo.GetByID(ctx, uuid.New(), d.ID)

	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
func TestPostgresRepository_ListByTenantID(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	deliveries, err := repo.ListByTenantID(ctx, tenantID, ListFilters{})
	if err != nil {
		t.Fatalf("list deliveries: %v", err)
	}

	if len(deliveries) != 1 {
		t.Fatalf("expected 1 delivery, got %d", len(deliveries))
	}

	if deliveries[0].ID != d.ID {
		t.Errorf("expected delivery ID %s, got %s", d.ID, deliveries[0].ID)
	}
}

func TestPostgresRepository_ListByTenantID_Empty(t *testing.T) {
	ctx, pool, tenantID, _, _ := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	deliveries, err := repo.ListByTenantID(ctx, tenantID, ListFilters{})
	if err != nil {
		t.Fatalf("list deliveries: %v", err)
	}

	if deliveries == nil {
		t.Fatal("expected non-nil empty delivery slice")
	}

	if len(deliveries) != 0 {
		t.Errorf("expected 0 deliveries, got %d", len(deliveries))
	}
}

func TestPostgresRepository_ClaimReady(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	const deliveryCount = 5

	for i := 0; i < deliveryCount; i++ {
		d := newTestDelivery(tenantID, eventID, endpointID)

		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("create delivery: %v", err)
		}
	}

	claimed, err := repo.ClaimReady(ctx, 3, 30*time.Second)
	if err != nil {
		t.Fatalf("claim deliveries: %v", err)
	}

	if len(claimed) != 3 {
		t.Fatalf("expected 3 claimed deliveries, got %d", len(claimed))
	}

	for _, d := range claimed {
		if d.Status != StatusProcessing {
			t.Errorf("expected status %q, got %q", StatusProcessing, d.Status)
		}

		if d.LeaseToken == nil || *d.LeaseToken == uuid.Nil {
			t.Error("expected a valid lease token")
		}

		if d.LeaseExpiresAt == nil || !d.LeaseExpiresAt.After(time.Now()) {
			t.Error("expected a future lease expiration")
		}

		if d.AttemptCount != 0 {
			t.Errorf("expected 0 attempts after claiming, got %d", d.AttemptCount)
		}
	}

	// Only two deliveries should remain available.
	remaining, err := repo.ClaimReady(ctx, 10, 30*time.Second)
	if err != nil {
		t.Fatalf("claim remaining deliveries: %v", err)
	}

	if len(remaining) != 2 {
		t.Errorf("expected 2 remaining deliveries, got %d", len(remaining))
	}
}

func TestPostgresRepository_ClaimReady_SkipsFutureDeliveries(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	_, err := pool.Exec(ctx, `
		UPDATE deliveries
		SET next_attempt_at = NOW() + INTERVAL '1 hour'
		WHERE id = $1
	`, d.ID)
	if err != nil {
		t.Fatalf("schedule delivery in future: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 10, 30*time.Second)
	if err != nil {
		t.Fatalf("claim deliveries: %v", err)
	}

	if len(claimed) != 0 {
		t.Errorf("expected 0 claimed deliveries, got %d", len(claimed))
	}
}

func TestPostgresRepository_ClaimReady_Concurrent(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	const (
		deliveryCount = 20
		claimLimit    = 10
	)

	for i := 0; i < deliveryCount; i++ {
		d := newTestDelivery(tenantID, eventID, endpointID)

		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("create delivery %d: %v", i, err)
		}
	}

	start := make(chan struct{})
	results := make(chan []Delivery, 2)
	errs := make(chan error, 2)

	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			claimed, err := repo.ClaimReady(ctx, claimLimit, 30*time.Second)
			if err != nil {
				errs <- err
				return
			}

			results <- claimed
		}()
	}

	close(start)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent claim failed: %v", err)
	}

	claimedIDs := make(map[uuid.UUID]struct{})

	for claimed := range results {
		if len(claimed) != claimLimit {
			t.Errorf("expected %d claimed deliveries, got %d", claimLimit, len(claimed))
		}

		for _, d := range claimed {
			if _, exists := claimedIDs[d.ID]; exists {
				t.Errorf("delivery %s was claimed more than once", d.ID)
			}

			claimedIDs[d.ID] = struct{}{}
		}
	}

	if len(claimedIDs) != deliveryCount {
		t.Errorf("expected %d unique claimed deliveries, got %d",
			deliveryCount, len(claimedIDs))
	}
}

func TestPostgresRepository_RenewLease(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	if len(claimed) != 1 {
		t.Fatalf("expected 1 claimed delivery, got %d", len(claimed))
	}

	originalExpiry := *claimed[0].LeaseExpiresAt
	token := *claimed[0].LeaseToken

	if err := repo.RenewLease(ctx, d.ID, token, 2*time.Minute); err != nil {
		t.Fatalf("renew lease: %v", err)
	}

	updated, err := repo.GetByID(ctx, tenantID, d.ID)
	if err != nil {
		t.Fatalf("get delivery: %v", err)
	}

	if updated.LeaseExpiresAt == nil {
		t.Fatal("expected lease expiration to remain populated")
	}

	if !updated.LeaseExpiresAt.After(originalExpiry) {
		t.Error("expected renewed lease to expire later")
	}
}

func TestPostgresRepository_MarkDelivered(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken
	completedAt := time.Now().UTC().Truncate(time.Microsecond)

	if err := repo.MarkDelivered(ctx, d.ID, token, completedAt); err != nil {
		t.Fatalf("mark delivered: %v", err)
	}

	updated, err := repo.GetByID(ctx, tenantID, d.ID)
	if err != nil {
		t.Fatalf("get delivery: %v", err)
	}

	if updated.Status != StatusDelivered {
		t.Errorf("expected status %q, got %q", StatusDelivered, updated.Status)
	}

	if updated.CompletedAt == nil || !updated.CompletedAt.Equal(completedAt) {
		t.Errorf("expected completion time %v, got %v", completedAt, updated.CompletedAt)
	}

	if updated.LeaseToken != nil || updated.LeaseExpiresAt != nil {
		t.Error("expected lease information to be cleared")
	}

	if updated.AttemptCount != 0 {
		t.Errorf("expected attempt count to remain 0, got %d", updated.AttemptCount)
	}
}

func TestPostgresRepository_ScheduleRetry(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken
	nextAttemptAt := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Microsecond)

	if err := repo.ScheduleRetry(ctx, d.ID, token, nextAttemptAt); err != nil {
		t.Fatalf("schedule retry: %v", err)
	}

	updated, err := repo.GetByID(ctx, tenantID, d.ID)
	if err != nil {
		t.Fatalf("get delivery: %v", err)
	}

	if updated.Status != StatusRetryScheduled {
		t.Errorf("expected status %q, got %q", StatusRetryScheduled, updated.Status)
	}

	if !updated.NextAttemptAt.Equal(nextAttemptAt) {
		t.Errorf("expected next attempt %v, got %v", nextAttemptAt, updated.NextAttemptAt)
	}

	if updated.LeaseToken != nil || updated.LeaseExpiresAt != nil {
		t.Error("expected lease information to be cleared")
	}

	if updated.CompletedAt != nil {
		t.Error("expected completion time to remain nil")
	}
}

func TestPostgresRepository_MarkFailed(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken
	completedAt := time.Now().UTC().Truncate(time.Microsecond)

	if err := repo.MarkFailed(ctx, d.ID, token, completedAt); err != nil {
		t.Fatalf("mark failed: %v", err)
	}

	updated, err := repo.GetByID(ctx, tenantID, d.ID)
	if err != nil {
		t.Fatalf("get delivery: %v", err)
	}

	if updated.Status != StatusFailed {
		t.Errorf("expected status %q, got %q", StatusFailed, updated.Status)
	}

	if updated.CompletedAt == nil || !updated.CompletedAt.Equal(completedAt) {
		t.Errorf("expected completion time %v, got %v", completedAt, updated.CompletedAt)
	}

	if updated.LeaseToken != nil || updated.LeaseExpiresAt != nil {
		t.Error("expected lease information to be cleared")
	}
}

func TestPostgresRepository_RejectsStaleLease(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	// Create four deliveries so each lease-protected operation
	// can be tested independently.
	for i := 0; i < 4; i++ {
		d := newTestDelivery(tenantID, eventID, endpointID)

		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("create delivery: %v", err)
		}
	}

	claimed, err := repo.ClaimReady(ctx, 4, 30*time.Second)
	if err != nil {
		t.Fatalf("claim deliveries: %v", err)
	}

	if len(claimed) != 4 {
		t.Fatalf("expected 4 claimed deliveries, got %d", len(claimed))
	}

	operations := []struct {
		name string
		run  func(Delivery, uuid.UUID) error
	}{
		{
			name: "RenewLease",
			run: func(d Delivery, token uuid.UUID) error {
				return repo.RenewLease(ctx, d.ID, token, 30*time.Second)
			},
		},
		{
			name: "MarkDelivered",
			run: func(d Delivery, token uuid.UUID) error {
				return repo.MarkDelivered(ctx, d.ID, token, time.Now().UTC())
			},
		},
		{
			name: "ScheduleRetry",
			run: func(d Delivery, token uuid.UUID) error {
				return repo.ScheduleRetry(ctx, d.ID, token, time.Now().UTC().Add(time.Minute))
			},
		},
		{
			name: "MarkFailed",
			run: func(d Delivery, token uuid.UUID) error {
				return repo.MarkFailed(ctx, d.ID, token, time.Now().UTC())
			},
		},
	}

	// First verify that an incorrect lease token is rejected.
	for i, operation := range operations {
		t.Run(operation.name+"_WrongToken", func(t *testing.T) {
			wrongToken := uuid.New()

			err := operation.run(claimed[i], wrongToken)
			if !errors.Is(err, ErrLeaseLost) {
				t.Errorf("expected ErrLeaseLost, got %v", err)
			}
		})
	}

	// Expire all leases while preserving their original tokens.
	_, err = pool.Exec(ctx, `
		UPDATE deliveries
		SET lease_expires_at = NOW() - INTERVAL '1 second'
		WHERE tenant_id = $1
	`, tenantID)
	if err != nil {
		t.Fatalf("expire delivery leases: %v", err)
	}

	// Even the original lease owner must now be rejected.
	for i, operation := range operations {
		t.Run(operation.name+"_ExpiredLease", func(t *testing.T) {
			token := *claimed[i].LeaseToken

			err := operation.run(claimed[i], token)
			if !errors.Is(err, ErrLeaseLost) {
				t.Errorf("expected ErrLeaseLost, got %v", err)
			}

			updated, err := repo.GetByID(ctx, tenantID, claimed[i].ID)
			if err != nil {
				t.Fatalf("get delivery: %v", err)
			}

			if updated.Status != StatusProcessing {
				t.Errorf("expected status to remain processing, got %q", updated.Status)
			}
		})
	}
}

func TestPostgresRepository_RejectsInvalidInputs(t *testing.T) {
	ctx, pool, _, _, _ := setupDeliveryTest(t)
	repo := NewPostgresRepository(pool)

	validID := uuid.New()
	now := time.Now().UTC()

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "ClaimReady_ZeroLimit",
			run: func() error {
				_, err := repo.ClaimReady(ctx, 0, 30*time.Second)
				return err
			},
		},
		{
			name: "ClaimReady_NegativeLease",
			run: func() error {
				_, err := repo.ClaimReady(ctx, 1, -time.Second)
				return err
			},
		},
		{
			name: "RenewLease_NilID",
			run: func() error {
				return repo.RenewLease(ctx, uuid.Nil, validID, 30*time.Second)
			},
		},
		{
			name: "RenewLease_ZeroDuration",
			run: func() error {
				return repo.RenewLease(ctx, validID, validID, 0)
			},
		},
		{
			name: "MarkDelivered_NilID",
			run: func() error {
				return repo.MarkDelivered(ctx, uuid.Nil, validID, now)
			},
		},
		{
			name: "MarkDelivered_ZeroCompletion",
			run: func() error {
				return repo.MarkDelivered(ctx, validID, validID, time.Time{})
			},
		},
		{
			name: "ScheduleRetry_NilToken",
			run: func() error {
				return repo.ScheduleRetry(ctx, validID, uuid.Nil, now)
			},
		},
		{
			name: "ScheduleRetry_ZeroTime",
			run: func() error {
				return repo.ScheduleRetry(ctx, validID, validID, time.Time{})
			},
		},
		{
			name: "MarkFailed_NilID",
			run: func() error {
				return repo.MarkFailed(ctx, uuid.Nil, validID, now)
			},
		},
		{
			name: "MarkFailed_ZeroCompletion",
			run: func() error {
				return repo.MarkFailed(ctx, validID, validID, time.Time{})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run()

			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestPostgresRepository_StartAttempt(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken

	attempt, err := repo.StartAttempt(ctx, d.ID, token)
	if err != nil {
		t.Fatalf("start attempt: %v", err)
	}

	if attempt.ID == uuid.Nil {
		t.Error("expected generated attempt ID")
	}

	if attempt.DeliveryID != d.ID {
		t.Errorf("expected delivery ID %s, got %s", d.ID, attempt.DeliveryID)
	}

	if attempt.AttemptNumber != 1 {
		t.Errorf("expected attempt number 1, got %d", attempt.AttemptNumber)
	}

	if attempt.StartedAt.IsZero() {
		t.Error("expected started_at to be populated")
	}

	var attemptCount int
	err = pool.QueryRow(ctx, `
		SELECT attempt_count
		FROM deliveries
		WHERE id = $1
	`, d.ID).Scan(&attemptCount)
	if err != nil {
		t.Fatalf("get attempt count: %v", err)
	}

	if attemptCount != 1 {
		t.Errorf("expected attempt count 1, got %d", attemptCount)
	}

	var recordCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM delivery_attempts
		WHERE delivery_id = $1
	`, d.ID).Scan(&recordCount)
	if err != nil {
		t.Fatalf("count attempt records: %v", err)
	}

	if recordCount != 1 {
		t.Errorf("expected 1 attempt record, got %d", recordCount)
	}
}

func TestPostgresRepository_StartAttempt_IncrementsAttemptNumber(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken

	for expected := 1; expected <= 3; expected++ {
		attempt, err := repo.StartAttempt(ctx, d.ID, token)
		if err != nil {
			t.Fatalf("start attempt %d: %v", expected, err)
		}

		if attempt.AttemptNumber != expected {
			t.Errorf(
				"expected attempt number %d, got %d",
				expected,
				attempt.AttemptNumber,
			)
		}
	}

	var attemptCount int
	err = pool.QueryRow(ctx, `
		SELECT attempt_count
		FROM deliveries
		WHERE id = $1
	`, d.ID).Scan(&attemptCount)
	if err != nil {
		t.Fatalf("get attempt count: %v", err)
	}

	if attemptCount != 3 {
		t.Errorf("expected attempt count 3, got %d", attemptCount)
	}
}

func TestPostgresRepository_StartAttempt_RejectsStaleLease(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)
	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken

	// First, verify that an incorrect token is rejected.
	_, err = repo.StartAttempt(ctx, d.ID, uuid.New())
	if !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("expected ErrLeaseLost for wrong token, got %v", err)
	}

	// Now expire the original lease.
	_, err = pool.Exec(ctx, `
		UPDATE deliveries
		SET lease_expires_at = NOW() - INTERVAL '1 second'
		WHERE id = $1
	`, d.ID)
	if err != nil {
		t.Fatalf("expire lease: %v", err)
	}

	// The original token must also be rejected.
	_, err = repo.StartAttempt(ctx, d.ID, token)
	if !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("expected ErrLeaseLost for expired lease, got %v", err)
	}

	var attemptCount int
	err = pool.QueryRow(ctx, `
		SELECT attempt_count
		FROM deliveries
		WHERE id = $1
	`, d.ID).Scan(&attemptCount)
	if err != nil {
		t.Fatalf("get attempt count: %v", err)
	}

	if attemptCount != 0 {
		t.Errorf("expected attempt count 0, got %d", attemptCount)
	}

	var recordCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM delivery_attempts
		WHERE delivery_id = $1
	`, d.ID).Scan(&recordCount)
	if err != nil {
		t.Fatalf("count attempt records: %v", err)
	}

	if recordCount != 0 {
		t.Errorf("expected 0 attempt records, got %d", recordCount)
	}
}

func createClaimedTestAttempt(
	t *testing.T,
	ctx context.Context,
	repo *PostgresRepository,
	tenantID uuid.UUID,
	eventID uuid.UUID,
	endpointID uuid.UUID,
) (*DeliveryAttempt, uuid.UUID) {
	t.Helper()

	d := newTestDelivery(tenantID, eventID, endpointID)

	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	if len(claimed) != 1 {
		t.Fatalf("expected 1 claimed delivery, got %d", len(claimed))
	}

	token := *claimed[0].LeaseToken

	attempt, err := repo.StartAttempt(ctx, d.ID, token)
	if err != nil {
		t.Fatalf("start delivery attempt: %v", err)
	}

	return attempt, token
}

func TestPostgresRepository_CompleteAttempt_HTTPResponse(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	attempt, _ := createClaimedTestAttempt(
		t, ctx, repo, tenantID, eventID, endpointID,
	)

	status := 200
	body := `{"received":true}`

	result := AttemptResult{
		ResponseStatus: &status,
		ResponseBody:   &body,
		DurationMS:     45,
		CompletedAt:    attempt.StartedAt.Add(time.Second),
	}

	if err := repo.CompleteAttempt(ctx, attempt.ID, result); err != nil {
		t.Fatalf("complete attempt: %v", err)
	}

	var storedStatus int
	var storedBody string
	var storedError *string
	var storedDuration int64

	err := pool.QueryRow(ctx, `
        SELECT response_status, response_body,
               error_message, duration_ms
        FROM delivery_attempts
        WHERE id = $1
    `, attempt.ID).Scan(
		&storedStatus,
		&storedBody,
		&storedError,
		&storedDuration,
	)
	if err != nil {
		t.Fatalf("get completed attempt: %v", err)
	}

	if storedStatus != status {
		t.Errorf("expected status %d, got %d", status, storedStatus)
	}

	if storedBody != body {
		t.Errorf("expected body %q, got %q", body, storedBody)
	}

	if storedError != nil {
		t.Errorf("expected nil error message, got %q", *storedError)
	}

	if storedDuration != 45 {
		t.Errorf("expected duration 45ms, got %d", storedDuration)
	}
}

func TestPostgresRepository_CompleteAttempt_NetworkError(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	attempt, _ := createClaimedTestAttempt(
		t, ctx, repo, tenantID, eventID, endpointID,
	)

	message := "connection timeout"

	result := AttemptResult{
		ErrorMessage: &message,
		DurationMS:   10000,
		CompletedAt:  attempt.StartedAt.Add(11 * time.Second),
	}

	if err := repo.CompleteAttempt(ctx, attempt.ID, result); err != nil {
		t.Fatalf("complete attempt: %v", err)
	}

	var responseStatus *int
	var errorMessage *string
	var storedDuration int64

	err := pool.QueryRow(ctx, `
        SELECT response_status, error_message, duration_ms
        FROM delivery_attempts
        WHERE id = $1
    `, attempt.ID).Scan(
		&responseStatus,
		&errorMessage,
		&storedDuration,
	)
	if err != nil {
		t.Fatalf("get completed attempt: %v", err)
	}

	if responseStatus != nil {
		t.Errorf("expected nil response status, got %d", *responseStatus)
	}

	if errorMessage == nil || *errorMessage != message {
		t.Errorf("expected error message %q, got %v", message, errorMessage)
	}

	if storedDuration != 10000 {
		t.Errorf("expected duration 10000ms, got %d", storedDuration)
	}
}

func TestPostgresRepository_CompleteAttempt_NotFound(t *testing.T) {
	ctx, pool, _, _, _ := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	status := 200
	result := AttemptResult{
		ResponseStatus: &status,
		CompletedAt:    time.Now().UTC(),
	}

	err := repo.CompleteAttempt(ctx, uuid.New(), result)

	if !errors.Is(err, ErrAttemptNotFound) {
		t.Fatalf("expected ErrAttemptNotFound, got %v", err)
	}
}

func TestPostgresRepository_CompleteAttempt_AlreadyCompleted(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	attempt, _ := createClaimedTestAttempt(
		t, ctx, repo, tenantID, eventID, endpointID,
	)

	status := 200
	result := AttemptResult{
		ResponseStatus: &status,
		CompletedAt:    attempt.StartedAt.Add(time.Second),
	}

	if err := repo.CompleteAttempt(ctx, attempt.ID, result); err != nil {
		t.Fatalf("first completion: %v", err)
	}

	err := repo.CompleteAttempt(ctx, attempt.ID, result)

	if !errors.Is(err, ErrAttemptAlreadyCompleted) {
		t.Fatalf("expected ErrAttemptAlreadyCompleted, got %v", err)
	}
}

func TestPostgresRepository_CompleteAttempt_InvalidResults(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	attempt, _ := createClaimedTestAttempt(
		t, ctx, repo, tenantID, eventID, endpointID,
	)

	validStatus := 200
	invalidLowStatus := 99
	invalidHighStatus := 600
	validBody := "OK"
	oversizedBody := strings.Repeat("x", maxResponseBodyBytes+1)
	// errorMessage := "connection timeout"

	tests := []struct {
		name   string
		result AttemptResult
	}{
		{
			name: "ZeroCompletionTime",
			result: AttemptResult{
				ResponseStatus: &validStatus,
			},
		},
		{
			name: "NegativeDuration",
			result: AttemptResult{
				ResponseStatus: &validStatus,
				DurationMS:     -1,
				CompletedAt:    time.Now().UTC(),
			},
		},
		{
			name: "StatusBelowRange",
			result: AttemptResult{
				ResponseStatus: &invalidLowStatus,
				CompletedAt:    time.Now().UTC(),
			},
		},
		{
			name: "StatusAboveRange",
			result: AttemptResult{
				ResponseStatus: &invalidHighStatus,
				CompletedAt:    time.Now().UTC(),
			},
		},
		{
			name: "ResponseBodyTooLarge",
			result: AttemptResult{
				ResponseStatus: &validStatus,
				ResponseBody:   &oversizedBody,
				CompletedAt:    time.Now().UTC(),
			},
		},
		{
			name: "MissingStatusAndError",
			result: AttemptResult{
				ResponseBody: &validBody,
				CompletedAt:  time.Now().UTC(),
			},
		},
		{
			name: "NilAttemptID",
			result: AttemptResult{
				ResponseStatus: &validStatus,
				CompletedAt:    time.Now().UTC(),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attemptID := attempt.ID

			if tt.name == "NilAttemptID" {
				attemptID = uuid.Nil
			}

			err := repo.CompleteAttempt(ctx, attemptID, tt.result)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestPostgresRepository_ListAttempts_InvalidInput(t *testing.T) {
	ctx, pool, tenantID, _, _ := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	_, err := repo.ListAttempts(ctx, uuid.Nil, uuid.New())
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for nil tenant ID, got %v", err)
	}

	_, err = repo.ListAttempts(ctx, tenantID, uuid.Nil)
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for nil delivery ID, got %v", err)
	}
}

func TestPostgresRepository_ListAttempts(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	d := newTestDelivery(tenantID, eventID, endpointID)
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	claimed, err := repo.ClaimReady(ctx, 1, 30*time.Second)
	if err != nil {
		t.Fatalf("claim delivery: %v", err)
	}

	token := *claimed[0].LeaseToken

	for i := 1; i <= 3; i++ {
		if _, err := repo.StartAttempt(ctx, d.ID, token); err != nil {
			t.Fatalf("start attempt %d: %v", i, err)
		}
	}

	attempts, err := repo.ListAttempts(ctx, tenantID, d.ID)
	if err != nil {
		t.Fatalf("list attempts: %v", err)
	}

	if len(attempts) != 3 {
		t.Fatalf("expected 3 attempts, got %d", len(attempts))
	}

	for i, attempt := range attempts {
		expected := i + 1

		if attempt.AttemptNumber != expected {
			t.Errorf(
				"expected attempt number %d at position %d, got %d",
				expected, i, attempt.AttemptNumber,
			)
		}

		if attempt.DeliveryID != d.ID {
			t.Errorf("expected delivery ID %s, got %s", d.ID, attempt.DeliveryID)
		}
	}
}

func TestPostgresRepository_ListAttempts_Empty(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	d := newTestDelivery(tenantID, eventID, endpointID)
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	attempts, err := repo.ListAttempts(ctx, tenantID, d.ID)
	if err != nil {
		t.Fatalf("list attempts: %v", err)
	}

	if attempts == nil {
		t.Fatal("expected non-nil empty attempts slice")
	}

	if len(attempts) != 0 {
		t.Errorf("expected 0 attempts, got %d", len(attempts))
	}
}

func TestPostgresRepository_ListAttempts_NotFound(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	d := newTestDelivery(tenantID, eventID, endpointID)
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create delivery: %v", err)
	}

	_, err := repo.ListAttempts(ctx, uuid.New(), d.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for wrong tenant, got %v", err)
	}

	_, err = repo.ListAttempts(ctx, tenantID, uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing delivery, got %v", err)
	}
}

func TestPostgresRepository_RecoverExpiredLeases(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	attempt, _ := createClaimedTestAttempt(
		t, ctx, repo, tenantID, eventID, endpointID,
	)

	// Simulate a worker crash by expiring the lease.
	_, err := pool.Exec(ctx, `
		UPDATE deliveries
		SET lease_expires_at = NOW() - INTERVAL '1 second'
		WHERE id = $1
	`, attempt.DeliveryID)
	if err != nil {
		t.Fatalf("expire delivery lease: %v", err)
	}

	recovered, err := repo.RecoverExpiredLeases(ctx, 100)
	if err != nil {
		t.Fatalf("recover expired leases: %v", err)
	}

	if recovered != 1 {
		t.Fatalf("expected 1 recovered delivery, got %d", recovered)
	}

	updated, err := repo.GetByID(ctx, tenantID, attempt.DeliveryID)
	if err != nil {
		t.Fatalf("get recovered delivery: %v", err)
	}

	if updated.Status != StatusRetryScheduled {
		t.Errorf("expected status %q, got %q", StatusRetryScheduled, updated.Status)
	}

	if updated.LeaseToken != nil || updated.LeaseExpiresAt != nil {
		t.Error("expected expired lease information to be cleared")
	}

	if updated.CompletedAt != nil {
		t.Error("expected completion time to remain nil")
	}

	if updated.AttemptCount != 1 {
		t.Errorf("expected attempt count 1, got %d", updated.AttemptCount)
	}

	if updated.NextAttemptAt.After(time.Now().UTC()) {
		t.Errorf("expected next attempt time to be due, got %v", updated.NextAttemptAt)
	}

	// The interrupted attempt must remain in history.
	attempts, err := repo.ListAttempts(ctx, tenantID, attempt.DeliveryID)
	if err != nil {
		t.Fatalf("list attempts: %v", err)
	}

	if len(attempts) != 1 {
		t.Fatalf("expected interrupted attempt to remain, got %d attempts", len(attempts))
	}

	if attempts[0].CompletedAt != nil {
		t.Error("expected interrupted attempt to remain incomplete")
	}
}

func TestPostgresRepository_RecoverExpiredLeases_Limit(t *testing.T) {
	ctx, pool, tenantID, eventID, endpointID := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	const deliveryCount = 3

	for i := 0; i < deliveryCount; i++ {
		d := newTestDelivery(tenantID, eventID, endpointID)

		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("create delivery: %v", err)
		}
	}

	claimed, err := repo.ClaimReady(ctx, deliveryCount, 30*time.Second)
	if err != nil {
		t.Fatalf("claim deliveries: %v", err)
	}

	if len(claimed) != deliveryCount {
		t.Fatalf("expected %d claimed deliveries, got %d", deliveryCount, len(claimed))
	}

	_, err = pool.Exec(ctx, `
		UPDATE deliveries
		SET lease_expires_at = NOW() - INTERVAL '1 second'
		WHERE tenant_id = $1
	`, tenantID)
	if err != nil {
		t.Fatalf("expire delivery leases: %v", err)
	}

	recovered, err := repo.RecoverExpiredLeases(ctx, 2)
	if err != nil {
		t.Fatalf("recover expired leases: %v", err)
	}

	if recovered != 2 {
		t.Errorf("expected 2 recovered deliveries, got %d", recovered)
	}

	var retryCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1 AND status = 'retry_scheduled'
	`, tenantID).Scan(&retryCount)
	if err != nil {
		t.Fatalf("count recovered deliveries: %v", err)
	}

	if retryCount != 2 {
		t.Errorf("expected 2 retry-scheduled deliveries, got %d", retryCount)
	}

	var processingCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1 AND status = 'processing'
	`, tenantID).Scan(&processingCount)
	if err != nil {
		t.Fatalf("count processing deliveries: %v", err)
	}

	if processingCount != 1 {
		t.Errorf("expected 1 unrecovered delivery, got %d", processingCount)
	}
}

func TestPostgresRepository_RecoverExpiredLeases_InvalidLimit(t *testing.T) {
	ctx, pool, _, _, _ := setupDeliveryTest(t)

	repo := NewPostgresRepository(pool)

	for _, limit := range []int{0, -1} {
		_, err := repo.RecoverExpiredLeases(ctx, limit)

		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("limit %d: expected ErrInvalidInput, got %v", limit, err)
		}
	}
}
