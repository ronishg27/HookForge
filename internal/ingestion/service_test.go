package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/event"
)

type fakeUnitOfWork struct {
	events           map[uuid.UUID]*event.Event
	idempotencyIndex map[string]uuid.UUID
	deliveries       map[uuid.UUID][]uuid.UUID

	subscribedEndpointIDs []uuid.UUID

	lookupErr       error
	createEventErr  error
	subscriptionErr error
	deliveryErr     error

	transactionCalls int
}

func newFakeUnitOfWork() *fakeUnitOfWork {
	return &fakeUnitOfWork{
		events:           make(map[uuid.UUID]*event.Event),
		idempotencyIndex: make(map[string]uuid.UUID),
		deliveries:       make(map[uuid.UUID][]uuid.UUID),
	}
}

func (u *fakeUnitOfWork) WithinTransaction(
	ctx context.Context,
	fn func(Transaction) error,
) error {
	u.transactionCalls++

	tx := &fakeTransaction{
		events:                cloneEvents(u.events),
		idempotencyIndex:      cloneIdempotencyIndex(u.idempotencyIndex),
		deliveries:            cloneDeliveries(u.deliveries),
		subscribedEndpointIDs: append([]uuid.UUID(nil), u.subscribedEndpointIDs...),
		lookupErr:             u.lookupErr,
		createEventErr:        u.createEventErr,
		subscriptionErr:       u.subscriptionErr,
		deliveryErr:           u.deliveryErr,
	}

	if err := fn(tx); err != nil {
		return err
	}

	u.events = tx.events
	u.idempotencyIndex = tx.idempotencyIndex
	u.deliveries = tx.deliveries

	return nil
}

type fakeTransaction struct {
	events           map[uuid.UUID]*event.Event
	idempotencyIndex map[string]uuid.UUID
	deliveries       map[uuid.UUID][]uuid.UUID

	subscribedEndpointIDs []uuid.UUID

	lookupErr       error
	createEventErr  error
	subscriptionErr error
	deliveryErr     error
}

func (tx *fakeTransaction) GetEventByIdempotencyKey(
	_ context.Context,
	tenantID uuid.UUID,
	key string,
) (*event.Event, error) {
	if tx.lookupErr != nil {
		return nil, tx.lookupErr
	}

	indexKey := tenantID.String() + ":" + key
	eventID, exists := tx.idempotencyIndex[indexKey]
	if !exists {
		return nil, event.ErrNotFound
	}

	return cloneEvent(tx.events[eventID]), nil
}

func (tx *fakeTransaction) CreateEvent(
	_ context.Context,
	e *event.Event,
) error {
	if tx.createEventErr != nil {
		return tx.createEventErr
	}

	e.CreatedAt = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	tx.events[e.ID] = cloneEvent(e)

	if e.IdempotencyKey != nil {
		indexKey := e.TenantID.String() + ":" + *e.IdempotencyKey
		tx.idempotencyIndex[indexKey] = e.ID
	}

	return nil
}

func (tx *fakeTransaction) ListSubscribedEndpointIDs(
	_ context.Context,
	_ uuid.UUID,
	_ string,
) ([]uuid.UUID, error) {
	if tx.subscriptionErr != nil {
		return nil, tx.subscriptionErr
	}

	return append([]uuid.UUID(nil), tx.subscribedEndpointIDs...), nil
}

func (tx *fakeTransaction) CreateDeliveries(
	_ context.Context,
	_ uuid.UUID,
	eventID uuid.UUID,
	endpointIDs []uuid.UUID,
) error {
	if tx.deliveryErr != nil {
		return tx.deliveryErr
	}

	tx.deliveries[eventID] = append(
		tx.deliveries[eventID],
		endpointIDs...,
	)

	return nil
}

func (tx *fakeTransaction) CountDeliveries(
	_ context.Context,
	tenantID uuid.UUID,
	eventID uuid.UUID,
) (int, error) {
	e, exists := tx.events[eventID]
	if !exists || e.TenantID != tenantID {
		return 0, nil
	}

	return len(tx.deliveries[eventID]), nil
}

func cloneEvent(e *event.Event) *event.Event {
	if e == nil {
		return nil
	}

	cloned := *e
	cloned.Payload = append(json.RawMessage(nil), e.Payload...)
	cloned.RequestHash = append([]byte(nil), e.RequestHash...)

	if e.IdempotencyKey != nil {
		key := *e.IdempotencyKey
		cloned.IdempotencyKey = &key
	}

	return &cloned
}

func cloneEvents(source map[uuid.UUID]*event.Event) map[uuid.UUID]*event.Event {
	cloned := make(map[uuid.UUID]*event.Event, len(source))

	for id, e := range source {
		cloned[id] = cloneEvent(e)
	}

	return cloned
}

func cloneIdempotencyIndex(source map[string]uuid.UUID) map[string]uuid.UUID {
	cloned := make(map[string]uuid.UUID, len(source))

	for key, id := range source {
		cloned[key] = id
	}

	return cloned
}

func cloneDeliveries(source map[uuid.UUID][]uuid.UUID) map[uuid.UUID][]uuid.UUID {
	cloned := make(map[uuid.UUID][]uuid.UUID, len(source))

	for eventID, endpointIDs := range source {
		cloned[eventID] = append([]uuid.UUID(nil), endpointIDs...)
	}

	return cloned
}

func TestService_Ingest_CreatesEventAndDeliveries(t *testing.T) {
	uow := newFakeUnitOfWork()

	endpointIDs := []uuid.UUID{
		uuid.New(),
		uuid.New(),
	}

	uow.subscribedEndpointIDs = endpointIDs

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:       uuid.New(),
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123"}`),
		IdempotencyKey: "order-123-created",
	}

	result, err := service.IngestEvent(context.Background(), input)
	if err != nil {
		t.Fatalf("ingest event: %v", err)
	}

	if result.EventID == uuid.Nil {
		t.Fatal("expected a generated event ID")
	}

	if result.EventType != input.EventType {
		t.Errorf("expected event type %q, got %q", input.EventType, result.EventType)
	}

	if result.Status != statusAccepted {
		t.Errorf("expected status %q, got %q", statusAccepted, result.Status)
	}

	if result.DeliveriesCreated != len(endpointIDs) {
		t.Errorf("expected %d deliveries, got %d", len(endpointIDs), result.DeliveriesCreated)
	}

	if result.CreatedAt.IsZero() {
		t.Error("expected a non-zero creation timestamp")
	}

	if len(uow.events) != 1 {
		t.Errorf("expected 1 stored event, got %d", len(uow.events))
	}

	if got := len(uow.deliveries[result.EventID]); got != len(endpointIDs) {
		t.Errorf("expected %d stored deliveries, got %d", len(endpointIDs), got)
	}
}

func TestService_Ingest_NoMatchingSubscriptions(t *testing.T) {
	uow := newFakeUnitOfWork()
	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:  uuid.New(),
		EventType: "invoice.created",
		Payload:   json.RawMessage(`{"invoice_id":"invoice-123"}`),
	}

	result, err := service.IngestEvent(context.Background(), input)
	if err != nil {
		t.Fatalf("ingest event: %v", err)
	}

	if result.EventID == uuid.Nil {
		t.Fatal("expected a generated event ID")
	}

	if result.DeliveriesCreated != 0 {
		t.Errorf("expected 0 deliveries, got %d", result.DeliveriesCreated)
	}

	if len(uow.events) != 1 {
		t.Errorf("expected 1 stored event, got %d", len(uow.events))
	}

	if len(uow.deliveries[result.EventID]) != 0 {
		t.Errorf("expected no stored deliveries, got %d", len(uow.deliveries[result.EventID]))
	}
}

func TestService_Ingest_IdempotentRequestReturnsOriginalResult(t *testing.T) {
	uow := newFakeUnitOfWork()
	uow.subscribedEndpointIDs = []uuid.UUID{
		uuid.New(),
		uuid.New(),
	}

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:       uuid.New(),
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123"}`),
		IdempotencyKey: "order-123-created",
	}

	firstResult, err := service.IngestEvent(context.Background(), input)
	if err != nil {
		t.Fatalf("first ingestion: %v", err)
	}

	// Change subscriptions to verify that a duplicate request
	// returns the original delivery count instead of creating new ones.
	uow.subscribedEndpointIDs = []uuid.UUID{
		uuid.New(),
		uuid.New(),
		uuid.New(),
	}

	secondResult, err := service.IngestEvent(context.Background(), input)
	if err != nil {
		t.Fatalf("duplicate ingestion: %v", err)
	}

	if secondResult.EventID != firstResult.EventID {
		t.Errorf("expected original event ID %s, got %s",
			firstResult.EventID, secondResult.EventID)
	}

	if secondResult.DeliveriesCreated != firstResult.DeliveriesCreated {
		t.Errorf("expected original delivery count %d, got %d",
			firstResult.DeliveriesCreated, secondResult.DeliveriesCreated)
	}

	if len(uow.events) != 1 {
		t.Errorf("expected 1 stored event, got %d", len(uow.events))
	}

	if got := len(uow.deliveries[firstResult.EventID]); got != 2 {
		t.Errorf("expected 2 stored deliveries, got %d", got)
	}
}

func TestService_Ingest_IdempotencyConflict(t *testing.T) {
	uow := newFakeUnitOfWork()
	uow.subscribedEndpointIDs = []uuid.UUID{uuid.New()}

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:       uuid.New(),
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123"}`),
		IdempotencyKey: "order-123-created",
	}

	firstResult, err := service.IngestEvent(context.Background(), input)
	if err != nil {
		t.Fatalf("first ingestion: %v", err)
	}

	conflictingInput := &IngestEventInput{
		TenantID:       input.TenantID,
		EventType:      input.EventType,
		Payload:        json.RawMessage(`{"order_id":"order-456"}`),
		IdempotencyKey: input.IdempotencyKey,
	}

	_, err = service.IngestEvent(context.Background(), conflictingInput)

	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	if len(uow.events) != 1 {
		t.Errorf("expected 1 stored event, got %d", len(uow.events))
	}

	if got := len(uow.deliveries[firstResult.EventID]); got != 1 {
		t.Errorf("expected 1 stored delivery, got %d", got)
	}
}

func TestService_Ingest_EventCreationFailure(t *testing.T) {
	uow := newFakeUnitOfWork()
	uow.createEventErr = errors.New("database insert failed")

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:  uuid.New(),
		EventType: "order.created",
		Payload:   json.RawMessage(`{"order_id":"order-123"}`),
	}

	_, err := service.IngestEvent(context.Background(), input)
	if !errors.Is(err, uow.createEventErr) {
		t.Fatalf("expected event creation error, got %v", err)
	}

	if len(uow.events) != 0 {
		t.Errorf("expected no stored events, got %d", len(uow.events))
	}
}

func TestService_Ingest_SubscriptionLookupFailure(t *testing.T) {
	uow := newFakeUnitOfWork()
	uow.subscriptionErr = errors.New("subscription query failed")

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:  uuid.New(),
		EventType: "order.created",
		Payload:   json.RawMessage(`{"order_id":"order-123"}`),
	}

	_, err := service.IngestEvent(context.Background(), input)
	if !errors.Is(err, uow.subscriptionErr) {
		t.Fatalf("expected subscription lookup error, got %v", err)
	}

	if len(uow.events) != 0 {
		t.Errorf("expected transaction rollback, found %d events", len(uow.events))
	}

	if len(uow.deliveries) != 0 {
		t.Errorf("expected no deliveries, found %d event entries", len(uow.deliveries))
	}
}

func TestService_Ingest_DeliveryCreationFailure(t *testing.T) {
	uow := newFakeUnitOfWork()
	uow.subscribedEndpointIDs = []uuid.UUID{uuid.New()}
	uow.deliveryErr = errors.New("delivery insert failed")

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:  uuid.New(),
		EventType: "order.created",
		Payload:   json.RawMessage(`{"order_id":"order-123"}`),
	}

	_, err := service.IngestEvent(context.Background(), input)
	if !errors.Is(err, uow.deliveryErr) {
		t.Fatalf("expected delivery creation error, got %v", err)
	}

	if len(uow.events) != 0 {
		t.Errorf("expected transaction rollback, found %d events", len(uow.events))
	}

	if len(uow.deliveries) != 0 {
		t.Errorf("expected no deliveries, found %d event entries", len(uow.deliveries))
	}
}

func TestService_Ingest_IdempotencyLookupFailure(t *testing.T) {
	uow := newFakeUnitOfWork()
	uow.lookupErr = errors.New("database lookup failed")

	service := NewService(uow)

	input := &IngestEventInput{
		TenantID:       uuid.New(),
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123"}`),
		IdempotencyKey: "order-123-created",
	}

	_, err := service.IngestEvent(context.Background(), input)
	if !errors.Is(err, uow.lookupErr) {
		t.Fatalf("expected idempotency lookup error, got %v", err)
	}

	if len(uow.events) != 0 {
		t.Errorf("expected no stored events, got %d", len(uow.events))
	}
}
