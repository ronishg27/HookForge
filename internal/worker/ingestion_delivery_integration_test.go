package worker

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/delivery"
	"github.com/ronishg27/HookForge/internal/endpoint"
	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/ingestion"
	"github.com/ronishg27/HookForge/internal/secret"
	"github.com/ronishg27/HookForge/internal/testsupport"
	"github.com/ronishg27/HookForge/internal/webhook"
)

// TestIngestionToWebhookDelivery tests the complete flow from event ingestion
// through worker delivery to a test HTTP server.
func TestIngestionToWebhookDelivery(t *testing.T) {
	ctx := context.Background()

	// 1. Set up database
	pool, ctx, tenantID := setupWorkerTestDB(t)

	// 2. Create test HTTP server to receive webhook
	var (
		receivedReq  *http.Request
		receivedBody []byte
		reqReceived  = make(chan struct{}, 1)
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedReq = r
		// Read body now while it's still available
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		receivedBody = body
		select {
		case reqReceived <- struct{}{}:
		default:
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"received":true}`))
	}))
	defer server.Close()

	// 3. Create endpoint pointing to test server
	// Need to use a valid URL that passes SSRF checks. httptest.Server uses 127.0.0.1
	// which is blocked. Use lvh.me which resolves to 127.0.0.1.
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
		"Integration test endpoint",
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
	payload := json.RawMessage(`{"order_id":"order-123","amount":99.99}`)
	idempotencyKey := "test-order-123"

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

	// 15. Wait for webhook to be received
	select {
	case <-reqReceived:
		// Received
	case <-time.After(5 * time.Second):
		cancelRuntime()
		<-runtimeErrCh
		t.Fatal("timed out waiting for webhook delivery")
	}

	// 16. Wait for delivery to be marked as delivered
	// The worker may still be updating the delivery status after the HTTP response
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
	case <-time.After(3 * time.Second):
		cancelRuntime()
		<-runtimeErrCh
		t.Fatal("timed out waiting for delivery to be marked delivered")
	}

	// 16. Verify webhook request
	if receivedReq == nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatal("no request received")
	}

	// Verify method
	if receivedReq.Method != http.MethodPost {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("expected POST, got %s", receivedReq.Method)
	}

	// Verify headers
	expectedHeaders := map[string]string{
		"Content-Type":           "application/json",
		"User-Agent":             "HookForge/1.0",
		"X-Hookforge-Event-Type": eventType,
	}

	for header, expected := range expectedHeaders {
		actual := receivedReq.Header.Get(header)
		if actual != expected {
			cancelRuntime()
			<-runtimeErrCh
			t.Errorf("header %s: expected %q, got %q", header, expected, actual)
		}
	}

	// Verify event ID header
	eventIDHeader := receivedReq.Header.Get("X-Hookforge-Event-Id")
	if eventIDHeader == "" {
		cancelRuntime()
		<-runtimeErrCh
		t.Error("missing X-Hookforge-Event-Id header")
	} else if _, err := uuid.Parse(eventIDHeader); err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("invalid event ID header: %v", err)
	}

	// Verify delivery ID header
	deliveryIDHeader := receivedReq.Header.Get("X-Hookforge-Delivery-Id")
	if deliveryIDHeader == "" {
		cancelRuntime()
		<-runtimeErrCh
		t.Error("missing X-Hookforge-Delivery-Id header")
	} else if _, err := uuid.Parse(deliveryIDHeader); err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("invalid delivery ID header: %v", err)
	}

	// Verify timestamp header
	timestampHeader := receivedReq.Header.Get("X-Hookforge-Timestamp")
	if timestampHeader == "" {
		cancelRuntime()
		<-runtimeErrCh
		t.Error("missing X-Hookforge-Timestamp header")
	}

	// Verify signature header
	signatureHeader := receivedReq.Header.Get("X-Hookforge-Signature")
	if signatureHeader == "" {
		cancelRuntime()
		<-runtimeErrCh
		t.Error("missing X-Hookforge-Signature header")
	}

	if !strings.HasPrefix(signatureHeader, "v1=") {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("signature header should start with v1=, got %q", signatureHeader)
	}

	// Verify HMAC signature
	// The signature is computed over "timestamp.body"
	// Use the body captured in the handler (receivedBody)
	timestamp := timestampHeader
	signingInput := timestamp + "." + string(receivedBody)
	mac := hmac.New(sha256.New, []byte(plaintextSecret))
	mac.Write([]byte(signingInput))
	expectedSignature := "v1=" + hex.EncodeToString(mac.Sum(nil))

	if signatureHeader != expectedSignature {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("signature mismatch: expected %s, got %s", expectedSignature, signatureHeader)
	}

	// Verify webhook envelope payload
	var envelope map[string]any
	if err := json.Unmarshal(receivedBody, &envelope); err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("unmarshal webhook envelope: %v", err)
	}

	if envelope["id"] != eventIDHeader {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("envelope id mismatch: expected %s, got %v", eventIDHeader, envelope["id"])
	}

	if envelope["type"] != eventType {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("envelope type mismatch: expected %s, got %v", eventType, envelope["type"])
	}

	if envelope["data"] == nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Error("envelope missing data field")
	}

	// 17. Verify delivery status is delivered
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

	// 18. Verify attempt record exists and indicates success
	var (
		attemptStatus   *int
		attemptDuration *int64
		attemptError    *string
	)
	err = pool.QueryRow(ctx, `
		SELECT response_status, duration_ms, error_message
		FROM delivery_attempts
		WHERE delivery_id = (
			SELECT id FROM deliveries WHERE tenant_id = $1 AND event_id = $2
		)
	`, tenantID, result.EventID).Scan(&attemptStatus, &attemptDuration, &attemptError)
	if err != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Fatalf("query attempt: %v", err)
	}

	if attemptStatus == nil || *attemptStatus != http.StatusOK {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected attempt status 200, got %v", attemptStatus)
	}

	if attemptDuration == nil || *attemptDuration < 0 {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected non-negative attempt duration, got %v", attemptDuration)
	}

	if attemptError != nil {
		cancelRuntime()
		<-runtimeErrCh
		t.Errorf("expected no attempt error, got %s", *attemptError)
	}

	// 19. Stop runtime cleanly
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

// setupWorkerTestDB creates a database pool and tenant for worker integration tests.
func setupWorkerTestDB(
	t *testing.T,
) (*pgxpool.Pool, context.Context, uuid.UUID) {
	t.Helper()

	pool := testsupport.OpenPool(t)
	ctx := context.Background()
	tenantID := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name)
		VALUES ($1, $2)
	`, tenantID, "Worker Integration Test Tenant")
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

// newTestWebhookClient creates a webhook Client that sends requests to the given
// httptest.Server. This mirrors the pattern used in internal/webhook/http_client_test.go
// but is defined here to avoid import cycles (webhook package cannot import worker).
func newTestWebhookClient(server *httptest.Server) *webhook.Client {
	target, err := url.Parse(server.URL)
	if err != nil {
		panic(err)
	}

	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(
			ctx context.Context,
			network string,
			_ string,
		) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(
				ctx,
				network,
				target.Host,
			)
		},
	}

	return webhook.NewClientWithTransportForTest(transport)
}
