package worker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ronishg27/HookForge/internal/delivery"
	"github.com/ronishg27/HookForge/internal/endpoint"
	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/webhook"
)

type fakeEventReader struct {
	event *event.Event
	err   error
	calls int
}

func (f *fakeEventReader) GetByID(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
) (*event.Event, error) {
	f.calls++
	return f.event, f.err
}

type fakeEndpointReader struct {
	endpoint    *endpoint.WebhookEndpoint
	secret      string
	getErr      error
	secretErr   error
	getCalls    int
	secretCalls int
}

func (f *fakeEndpointReader) GetByID(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
) (*endpoint.WebhookEndpoint, error) {
	f.getCalls++
	return f.endpoint, f.getErr
}

func (f *fakeEndpointReader) GetSigningSecret(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
) (string, error) {
	f.secretCalls++
	return f.secret, f.secretErr
}

type fakeDeliveryExecutionRepository struct {
	attempt *delivery.DeliveryAttempt

	startErr     error
	completeErr  error
	deliveredErr error
	failedErr    error

	startCalls     int
	completeCalls  int
	deliveredCalls int
	failedCalls    int

	lastAttemptResult delivery.AttemptResult
}

func (f *fakeDeliveryExecutionRepository) StartAttempt(
	_ context.Context,
	deliveryID uuid.UUID,
	_ uuid.UUID,
) (*delivery.DeliveryAttempt, error) {
	f.startCalls++

	if f.startErr != nil {
		return nil, f.startErr
	}

	attempt := &delivery.DeliveryAttempt{
		ID:            uuid.New(),
		DeliveryID:    deliveryID,
		AttemptNumber: 1,
		StartedAt:     time.Now().UTC(),
	}

	f.attempt = attempt

	return attempt, nil
}

func (f *fakeDeliveryExecutionRepository) CompleteAttempt(
	_ context.Context,
	_ uuid.UUID,
	result delivery.AttemptResult,
) error {
	f.completeCalls++
	f.lastAttemptResult = result
	return f.completeErr
}

func (f *fakeDeliveryExecutionRepository) MarkDelivered(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
	_ time.Time,
) error {
	f.deliveredCalls++
	return f.deliveredErr
}

func (f *fakeDeliveryExecutionRepository) MarkFailed(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
	_ time.Time,
) error {
	f.failedCalls++
	return f.failedErr
}

type fakeWebhookSender struct {
	result *webhook.HTTPResult
	err    error
	calls  int
	input  webhook.DeliveryRequest
}

func (f *fakeWebhookSender) Send(
	_ context.Context,
	input webhook.DeliveryRequest,
) (*webhook.HTTPResult, error) {
	f.calls++
	f.input = input
	return f.result, f.err
}

func newWebhookProcessorFixture() (
	*WebhookDeliveryProcessor,
	*fakeEventReader,
	*fakeEndpointReader,
	*fakeDeliveryExecutionRepository,
	*fakeWebhookSender,
	delivery.Delivery,
) {
	tenantID := uuid.New()
	eventID := uuid.New()
	endpointID := uuid.New()

	leaseToken := uuid.New()

	eventReader := &fakeEventReader{
		event: &event.Event{
			ID:        eventID,
			TenantID:  tenantID,
			EventType: "order.created",
			Payload:   json.RawMessage(`{"order_id":"order-123"}`),
			CreatedAt: time.Now().UTC(),
		},
	}

	endpointReader := &fakeEndpointReader{
		endpoint: &endpoint.WebhookEndpoint{
			ID:       endpointID,
			TenantID: tenantID,
			URL:      "https://example.com/webhook",
			IsActive: true,
		},
		secret: "whsec_test-signing-secret",
	}

	deliveryRepository := &fakeDeliveryExecutionRepository{}

	webhookSender := &fakeWebhookSender{
		result: &webhook.HTTPResult{
			ResponseStatus: intPointer(200),
			ResponseBody:   stringPointer(`{"received":true}`),
			DurationMS:     45,
		},
	}

	processor, _ := NewWebhookDeliveryProcessor(
		eventReader,
		endpointReader,
		deliveryRepository,
		webhookSender,
	)

	d := delivery.Delivery{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EventID:    eventID,
		EndpointID: endpointID,
		Status:     delivery.StatusProcessing,
		LeaseToken: &leaseToken,
	}

	return processor,
		eventReader,
		endpointReader,
		deliveryRepository,
		webhookSender,
		d
}

func intPointer(value int) *int {
	return &value
}

func stringPointer(value string) *string {
	return &value
}

func TestWebhookDeliveryProcessor_Process_Success(t *testing.T) {
	processor, events, endpoints, deliveries, sender, d :=
		newWebhookProcessorFixture()

	err := processor.Process(context.Background(), d)
	if err != nil {
		t.Fatalf("process delivery: %v", err)
	}

	if events.calls != 1 {
		t.Errorf("expected 1 event lookup, got %d", events.calls)
	}

	if endpoints.getCalls != 1 {
		t.Errorf("expected 1 endpoint lookup, got %d", endpoints.getCalls)
	}

	if endpoints.secretCalls != 1 {
		t.Errorf("expected 1 secret lookup, got %d", endpoints.secretCalls)
	}

	if deliveries.startCalls != 1 {
		t.Errorf("expected 1 attempt start, got %d", deliveries.startCalls)
	}

	if sender.calls != 1 {
		t.Errorf("expected 1 webhook request, got %d", sender.calls)
	}

	if deliveries.completeCalls != 1 {
		t.Errorf("expected 1 attempt completion, got %d", deliveries.completeCalls)
	}

	if deliveries.deliveredCalls != 1 {
		t.Errorf("expected 1 successful delivery transition, got %d", deliveries.deliveredCalls)
	}

	if deliveries.failedCalls != 0 {
		t.Errorf("expected no failure transition, got %d", deliveries.failedCalls)
	}

	if sender.input.EventID != d.EventID {
		t.Errorf("unexpected event ID in request")
	}

	if sender.input.DeliveryID != d.ID {
		t.Errorf("unexpected delivery ID in request")
	}

	if sender.input.EndpointURL != endpoints.endpoint.URL {
		t.Errorf("unexpected endpoint URL")
	}

	if string(sender.input.Secret) != endpoints.secret {
		t.Error("expected decrypted signing secret in webhook request")
	}

	if deliveries.lastAttemptResult.ResponseStatus == nil ||
		*deliveries.lastAttemptResult.ResponseStatus != 200 {
		t.Error("expected HTTP 200 to be recorded")
	}

	if deliveries.lastAttemptResult.CompletedAt.IsZero() {
		t.Error("expected attempt completion time")
	}
}

func TestWebhookDeliveryProcessor_Process_InactiveEndpoint(t *testing.T) {
	processor, _, endpoints, deliveries, sender, d :=
		newWebhookProcessorFixture()

	endpoints.endpoint.IsActive = false

	err := processor.Process(context.Background(), d)
	if err != nil {
		t.Fatalf("process inactive endpoint: %v", err)
	}

	if deliveries.failedCalls != 1 {
		t.Errorf("expected delivery to be marked failed, got %d calls", deliveries.failedCalls)
	}

	if deliveries.startCalls != 0 {
		t.Error("should not start an attempt for an inactive endpoint")
	}

	if sender.calls != 0 {
		t.Error("should not send webhook to an inactive endpoint")
	}
}

func TestWebhookDeliveryProcessor_Process_NetworkFailure(t *testing.T) {
	processor, _, _, deliveries, sender, d :=
		newWebhookProcessorFixture()

	sender.result = nil
	sender.err = errors.New("connection refused")

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, sender.err) {
		t.Fatalf("expected network error, got %v", err)
	}

	if deliveries.startCalls != 1 {
		t.Errorf("expected 1 attempt start, got %d", deliveries.startCalls)
	}

	if deliveries.completeCalls != 1 {
		t.Errorf("expected failed attempt to be persisted, got %d completions", deliveries.completeCalls)
	}

	if deliveries.lastAttemptResult.ErrorMessage == nil {
		t.Fatal("expected network error to be recorded")
	}

	if *deliveries.lastAttemptResult.ErrorMessage != sender.err.Error() {
		t.Errorf("unexpected recorded error: %q", *deliveries.lastAttemptResult.ErrorMessage)
	}

	if deliveries.deliveredCalls != 0 {
		t.Error("network failure must not mark delivery as delivered")
	}
}

func TestWebhookDeliveryProcessor_Process_HTTPFailure(t *testing.T) {
	processor, _, _, deliveries, sender, d :=
		newWebhookProcessorFixture()

	sender.result = &webhook.HTTPResult{
		ResponseStatus: intPointer(503),
		ResponseBody:   stringPointer(`{"error":"unavailable"}`),
		DurationMS:     100,
	}

	err := processor.Process(context.Background(), d)
	if err == nil {
		t.Fatal("expected HTTP failure")
	}

	if deliveries.completeCalls != 1 {
		t.Errorf("expected HTTP outcome to be recorded, got %d", deliveries.completeCalls)
	}

	if deliveries.deliveredCalls != 0 {
		t.Error("HTTP 503 must not mark delivery as delivered")
	}

	if deliveries.lastAttemptResult.ResponseStatus == nil ||
		*deliveries.lastAttemptResult.ResponseStatus != 503 {
		t.Error("expected HTTP 503 to be recorded")
	}
}

func TestWebhookDeliveryProcessor_Process_EventLookupFailure(t *testing.T) {
	processor, events, endpoints, deliveries, sender, d :=
		newWebhookProcessorFixture()

	lookupErr := errors.New("event lookup failed")
	events.err = lookupErr

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, lookupErr) {
		t.Fatalf("expected event lookup error, got %v", err)
	}

	if endpoints.getCalls != 0 || deliveries.startCalls != 0 || sender.calls != 0 {
		t.Error("processing continued after event lookup failure")
	}
}

func TestWebhookDeliveryProcessor_Process_EndpointLookupFailure(t *testing.T) {
	processor, _, endpoints, deliveries, sender, d :=
		newWebhookProcessorFixture()

	lookupErr := errors.New("endpoint lookup failed")
	endpoints.getErr = lookupErr

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, lookupErr) {
		t.Fatalf("expected endpoint lookup error, got %v", err)
	}

	if endpoints.secretCalls != 0 || deliveries.startCalls != 0 || sender.calls != 0 {
		t.Error("processing continued after endpoint lookup failure")
	}
}

func TestWebhookDeliveryProcessor_Process_SecretDecryptionFailure(t *testing.T) {
	processor, _, endpoints, deliveries, sender, d :=
		newWebhookProcessorFixture()

	decryptionErr := errors.New("secret decryption failed")
	endpoints.secretErr = decryptionErr

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, decryptionErr) {
		t.Fatalf("expected decryption error, got %v", err)
	}

	if deliveries.startCalls != 0 || sender.calls != 0 {
		t.Error("attempt should not start when secret retrieval fails")
	}
}

func TestWebhookDeliveryProcessor_Process_StartAttemptFailure(t *testing.T) {
	processor, _, _, deliveries, sender, d :=
		newWebhookProcessorFixture()

	startErr := errors.New("attempt creation failed")
	deliveries.startErr = startErr

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, startErr) {
		t.Fatalf("expected attempt creation error, got %v", err)
	}

	if sender.calls != 0 {
		t.Error("webhook should not be sent when attempt creation fails")
	}

	if deliveries.completeCalls != 0 {
		t.Error("attempt completion should not run")
	}
}

func TestWebhookDeliveryProcessor_Process_CompleteAttemptFailure(t *testing.T) {
	processor, _, _, deliveries, sender, d :=
		newWebhookProcessorFixture()

	completeErr := errors.New("attempt persistence failed")
	deliveries.completeErr = completeErr

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, completeErr) {
		t.Fatalf("expected attempt persistence error, got %v", err)
	}

	if sender.calls != 1 {
		t.Errorf("expected 1 webhook request, got %d", sender.calls)
	}

	if deliveries.completeCalls != 1 {
		t.Errorf("expected 1 completion attempt, got %d", deliveries.completeCalls)
	}

	if deliveries.deliveredCalls != 0 {
		t.Error("delivery must not be marked delivered when attempt persistence fails")
	}
}

func TestWebhookDeliveryProcessor_Process_MarkDeliveredFailure(t *testing.T) {
	processor, _, _, deliveries, sender, d :=
		newWebhookProcessorFixture()

	transitionErr := errors.New("delivery update failed")
	deliveries.deliveredErr = transitionErr

	err := processor.Process(context.Background(), d)

	if !errors.Is(err, transitionErr) {
		t.Fatalf("expected delivery transition error, got %v", err)
	}

	if sender.calls != 1 {
		t.Errorf("expected 1 webhook request, got %d", sender.calls)
	}

	if deliveries.completeCalls != 1 {
		t.Errorf("expected 1 completed attempt record, got %d", deliveries.completeCalls)
	}

	if deliveries.deliveredCalls != 1 {
		t.Errorf("expected 1 delivery transition attempt, got %d", deliveries.deliveredCalls)
	}
}
