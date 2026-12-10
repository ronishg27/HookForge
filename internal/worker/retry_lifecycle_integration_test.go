package worker

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
	"github.com/ronishg27/HookForge/internal/endpoint"
	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/ingestion"
	"github.com/ronishg27/HookForge/internal/secret"
)

// TestWebhookRetryLifecycle tests the complete retry flow:
// first attempt returns HTTP 500, second attempt returns HTTP 200,
// delivery ends in delivered state with attempt_count = 2.
func TestWebhookRetryLifecycle(t *testing.T) {
	ctx := context.Background()

	// 1. Set up database
	pool, ctx, tenantID := setupWorkerTestDB(t)

	// 2. Create test HTTP server that returns 500 on first request, 200 on second
	var (
		requests      []*http.Request
		requestBodies [][]byte
		requestCount  atomic.Int32
		reqReceived   = make(chan struct{}, 2)
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read body now while it's still available
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		// Track this request
		requests = append(requests, r)
		requestBodies = append(requestBodies, body)
		count := requestCount.Add(1)

		// First request gets 500, second gets 200
		if count == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"internal server error"}`))
		} else {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"received":true}`))
		}

		select {
		case reqReceived <- struct{}{}:
		default:
		}
	}))
	defer server.Close()

	// 3. Create endpoint pointing to test server
	testURL := strings.Replace(server.URL, "127.0.0.1", "lvh.me", 1)

	// 4. Create secret manager and generate/encrypt signing secret
	masterKey := make([]byte, 32)
	for i := range masterKey {
		masterKey[i] = byte(i)
	}
	manager, err := secret.NewManager(masterKey)
	if err != nil {
		t.Fatalf("create secret manager: %v", err)
	}

	plaintextSecret, err := manager.GenerateSecret()
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}

	endpointID := uuid.New()
	encryptedSecret, err := manager.Encrypt(plaintextSecret, tenantID, endpointID)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}

	// 5. Create endpoint in database
	_, err = pool.Exec(ctx, `
		INSERT INTO webhook_endpoints (
			id, tenant_id, url, description,
			signing_secret_encrypted, is_active
		)
		VALUES ($1, $2, $3, $4, $5, TRUE)
	`,
		endpointID,
		tenantID,
		testURL,
		"Retry lifecycle test endpoint",
		encryptedSecret,
	)
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	// 6. Create subscription
	subscriptionID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO endpoint_subscriptions (
			id, tenant_id, endpoint_id, event_type
		)
		VALUES ($1, $2, $3, $4)
	`,
		subscriptionID,
		tenantID,
		endpointID,
		"order.created",
	)
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}

	// 7. Build real ingestion service
	ingestionUow := ingestion.NewPostgresUnitOfWork(pool)
	ingestionService := ingestion.NewService(ingestionUow)

	// 8. Build real repositories
	eventRepo := event.NewPostgresRepository(pool)
	endpointRepo := endpoint.NewPostgresRepository(pool)
	endpointService := endpoint.NewService(endpointRepo, manager)
	deliveryRepo := delivery.NewPostgresRepository(pool, pool)

	// 9. Build real webhook client pointing to test server
	webhookClient := newTestWebhookClient(server)

	// 10. Build retry policy (fast for tests)
	retryPolicy, err := NewRetryPolicy(3, 10*time.Millisecond, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("create retry policy: %v", err)
	}

	// 11. Build real processor
	processor, err := NewWebhookDeliveryProcessor(
		eventRepo,
		endpointService,
		deliveryRepo,
		webhookClient,
		retryPolicy,
	)
	if err != nil {
		t.Fatalf("create processor: %v", err)
	}

	// 12. Build and start runtime with fast test config
	runtime, err := NewRuntime(
		deliveryRepo,
		processor,
		RuntimeConfig{
			WorkerCount:            1,
			ChannelCapacity:        10,
			LeaseDuration:          2 * time.Second,
			LeaseRenewalInterval:   500 * time.Millisecond,
			DispatcherPollInterval: 50 * time.Millisecond,
			RecoveryBatchSize:      10,
			RecoveryPollInterval:   1 * time.Second,
			ShutdownGracePeriod:    5 * time.Second,
			MaxDeliveryAttempts:    8,
		},
	)
	if err != nil {
		t.Fatalf("create runtime: %v", err)
	}

	// 13. Start runtime
	runtimeCtx, cancelRuntime := context.WithCancel(ctx)
	defer cancelRuntime()

	runtimeErrCh := make(chan error, 1)
	go func() {
		runtimeErrCh <- runtime.Run(runtimeCtx)
	}()

	// Give runtime a moment to start
	time.Sleep(100 * time.Millisecond)

	// 14. Ingest an event
	eventType := "order.created"
	payload := json.RawMessage(`{"order_id":"order-retry-test","amount":49.99}`)
	idempotencyKey := "test-retry-order-123"

	result, err := ingestionService.IngestEvent(ctx, &ingestion.IngestEventInput{
		TenantID:       tenantID,
		EventType:      eventType,
		Payload:        payload,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("ingest event: %v", err)
	}

	if result.EventID == uuid.Nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatal("expected event ID")
	}

	if result.DeliveriesCreated != 1 {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("expected 1 delivery created, got %d", result.DeliveriesCreated)
	}

	// 15. Wait for both webhook requests to be received (500 then 200)
	for i := 0; i < 2; i++ {
		select {
		case <-reqReceived:
			// Received
		case <-time.After(5 * time.Second):
			cancelRuntime()
			<-runtimeErrCh
			t.Fatalf("timed out waiting for webhook request %d", i+1)
		}
	}

	// 16. Wait for delivery to be marked as delivered
	deliveryDelivered := make(chan struct{}, 1)
	go func() {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			var status string
			err := pool.QueryRow(ctx, `
				SELECT status FROM deliveries
				WHERE tenant_id = $1 AND event_id = $2
			`, tenantID, result.EventID).Scan(&status)
			if err == nil && status == "delivered" {
				select {
				case deliveryDelivered <- struct{}{}:
				default:
				}
				return
			}
		}
	}()

	select {
	case <-deliveryDelivered:
		// Delivery is now marked as delivered
	case <-time.After(5 * time.Second):
		cancelRuntime()
		<-runtimeErrCh
		t.Fatal("timed out waiting for delivery to be marked delivered")
	}

	// 17. Verify exactly two requests were received
	if len(requests) != 2 {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("expected exactly 2 requests, got %d", len(requests))
	}

	// 18. Verify both requests refer to the same delivery ID and event ID
	var deliveryIDHeader string
	var eventIDHeader string

	for i, req := range requests {
		// Verify method
		if req.Method != http.MethodPost {
			cancelRuntime()
			<-runtimeErrCh
			t.Fatalf("request %d: expected POST, got %s", i+1, req.Method)
		}

		// Verify headers
		expectedHeaders := map[string]string{
			"Content-Type":           "application/json",
			"User-Agent":             "HookForge/1.0",
			"X-Hookforge-Event-Type": eventType,
		}

		for header, expected := range expectedHeaders {
			actual := req.Header.Get(header)
			if actual != expected {
				cancelRuntime()
				<-runtimeErrCh
				t.Errorf("request %d: header %s: expected %q, got %q", i+1, header, expected, actual)
			}
		}

		// Verify event ID header - should be same for both requests
		currEventID := req.Header.Get("X-Hookforge-Event-Id")
		if currEventID == "" {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: missing X-Hookforge-Event-Id header", i+1)
		} else if i == 0 {
			eventIDHeader = currEventID
		} else if currEventID != eventIDHeader {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: event ID mismatch: expected %s, got %s", i+1, eventIDHeader, currEventID)
		}

		// Verify delivery ID header - should be same for both requests
		currDeliveryID := req.Header.Get("X-Hookforge-Delivery-Id")
		if currDeliveryID == "" {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: missing X-Hookforge-Delivery-Id header", i+1)
		} else if i == 0 {
			deliveryIDHeader = currDeliveryID
		} else if currDeliveryID != deliveryIDHeader {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: delivery ID mismatch: expected %s, got %s", i+1, deliveryIDHeader, currDeliveryID)
		}

		// Verify timestamp header
		timestampHeader := req.Header.Get("X-Hookforge-Timestamp")
		if timestampHeader == "" {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: missing X-Hookforge-Timestamp header", i+1)
		}

		// Verify signature header
		signatureHeader := req.Header.Get("X-Hookforge-Signature")
		if signatureHeader == "" {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: missing X-Hookforge-Signature header", i+1)
		}

		if !strings.HasPrefix(signatureHeader, "v1=") {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: signature header should start with v1=, got %q", i+1, signatureHeader)
		}

		// Verify HMAC signature
		// The signature is computed over "timestamp.body"
		// Use the body captured in the handler
		timestamp := timestampHeader
		signingInput := timestamp + "." + string(requestBodies[i])
		mac := hmac.New(sha256.New, []byte(plaintextSecret))
		mac.Write([]byte(signingInput))
		expectedSignature := "v1=" + hex.EncodeToString(mac.Sum(nil))

		if signatureHeader != expectedSignature {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: signature mismatch: expected %s, got %s", i+1, expectedSignature, signatureHeader)
		}

		// Verify webhook envelope payload
		var envelope map[string]any
		if err := json.Unmarshal(requestBodies[i], &envelope); err != nil {
			cancelRuntime()
			<-runtimeErrCh
			t.Fatalf("request %d: unmarshal webhook envelope: %v", i+1, err)
		}

		if envelope["id"] != eventIDHeader {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: envelope id mismatch: expected %s, got %v", i+1, eventIDHeader, envelope["id"])
		}

		if envelope["type"] != eventType {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: envelope type mismatch: expected %s, got %v", i+1, eventType, envelope["type"])
		}

		if envelope["data"] == nil {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("request %d: envelope missing data field", i+1)
		}
	}

	// 19. Verify delivery status is delivered
	var deliveryStatus string
	err = pool.QueryRow(ctx, `
		SELECT status FROM deliveries
		WHERE tenant_id = $1 AND event_id = $2
	`, tenantID, result.EventID).Scan(&deliveryStatus)
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("query delivery status: %v", err)
	}

	if deliveryStatus != "delivered" {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected delivery status 'delivered', got %s", deliveryStatus)
	}

	// 20. Verify delivery attempt_count = 2
	var attemptCount int
	err = pool.QueryRow(ctx, `
		SELECT attempt_count FROM deliveries
		WHERE tenant_id = $1 AND event_id = $2
	`, tenantID, result.EventID).Scan(&attemptCount)
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("query attempt_count: %v", err)
	}

	if attemptCount != 2 {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected attempt_count = 2, got %d", attemptCount)
	}

	// 21. Verify exactly two attempt records exist, both completed
	var attemptStatus1, attemptStatus2 *int
	var attemptDuration1, attemptDuration2 *int64
	var attemptError1, attemptError2 *string
	err = pool.QueryRow(ctx, `
		SELECT response_status, duration_ms, error_message
		FROM delivery_attempts
		WHERE delivery_id = (
			SELECT id FROM deliveries WHERE tenant_id = $1 AND event_id = $2
		)
		ORDER BY attempt_number ASC
	`, tenantID, result.EventID).Scan(&attemptStatus1, &attemptDuration1, &attemptError1)
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("query first attempt: %v", err)
	}

	err = pool.QueryRow(ctx, `
		SELECT response_status, duration_ms, error_message
		FROM delivery_attempts
		WHERE delivery_id = (
			SELECT id FROM deliveries WHERE tenant_id = $1 AND event_id = $2
		)
		ORDER BY attempt_number DESC
	`, tenantID, result.EventID).Scan(&attemptStatus2, &attemptDuration2, &attemptError2)
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("query second attempt: %v", err)
	}

	// First attempt should be HTTP 500
	if attemptStatus1 == nil || *attemptStatus1 != http.StatusInternalServerError {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected first attempt status 500, got %v", attemptStatus1)
	}

	// Second attempt should be HTTP 200
	if attemptStatus2 == nil || *attemptStatus2 != http.StatusOK {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected second attempt status 200, got %v", attemptStatus2)
	}

	// Both should have non-negative durations
	if attemptDuration1 == nil || *attemptDuration1 < 0 {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected non-negative first attempt duration, got %v", attemptDuration1)
	}
	if attemptDuration2 == nil || *attemptDuration2 < 0 {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected non-negative second attempt duration, got %v", attemptDuration2)
	}

	// Verify retry did not create a second delivery
	var deliveryCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM deliveries
		WHERE tenant_id = $1 AND event_id = $2
	`, tenantID, result.EventID).Scan(&deliveryCount)
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("query delivery count: %v", err)
	}

	if deliveryCount != 1 {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected exactly 1 delivery, got %d", deliveryCount)
	}

	// 22. Stop runtime cleanly
	cancelRuntime()

	select {
	case err := <-runtimeErrCh:
		if err != nil {
			t.Errorf("runtime shutdown error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runtime did not shut down in time")
	}
}
