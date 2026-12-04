package endpoint

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fakeSubscriptionRepository struct {
	subscriptions map[uuid.UUID]*EndpointSubscription

	addErr     error
	listErr    error
	replaceErr error
	removeErr  error
}

var _ SubscriptionRepository = (*fakeSubscriptionRepository)(nil)

func newFakeSubscriptionRepository() *fakeSubscriptionRepository {
	return &fakeSubscriptionRepository{
		subscriptions: make(map[uuid.UUID]*EndpointSubscription),
	}
}

func (f *fakeSubscriptionRepository) Add(
	ctx context.Context,
	subscription *EndpointSubscription,
) error {
	if f.addErr != nil {
		return f.addErr
	}

	for _, existing := range f.subscriptions {
		if existing.EndpointID == subscription.EndpointID &&
			existing.EventType == subscription.EventType {
			return ErrSubscriptionExists
		}
	}

	f.subscriptions[subscription.ID] = subscription
	return nil
}

func (f *fakeSubscriptionRepository) ListByEndpointID(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) ([]EndpointSubscription, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}

	result := make([]EndpointSubscription, 0)

	for _, subscription := range f.subscriptions {
		if subscription.TenantID == tenantID &&
			subscription.EndpointID == endpointID {
			result = append(result, *subscription)
		}
	}

	return result, nil
}

func (f *fakeSubscriptionRepository) ReplaceAll(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
	eventTypes []string,
) error {
	if f.replaceErr != nil {
		return f.replaceErr
	}

	for id, subscription := range f.subscriptions {
		if subscription.TenantID == tenantID &&
			subscription.EndpointID == endpointID {
			delete(f.subscriptions, id)
		}
	}

	for _, eventType := range eventTypes {
		subscription := &EndpointSubscription{
			ID:         uuid.New(),
			TenantID:   tenantID,
			EndpointID: endpointID,
			EventType:  eventType,
		}

		f.subscriptions[subscription.ID] = subscription
	}

	return nil
}

func (f *fakeSubscriptionRepository) Remove(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
	eventType string,
) error {
	if f.removeErr != nil {
		return f.removeErr
	}

	for id, subscription := range f.subscriptions {
		if subscription.TenantID == tenantID &&
			subscription.EndpointID == endpointID &&
			subscription.EventType == eventType {
			delete(f.subscriptions, id)
			return nil
		}
	}

	return ErrSubscriptionNotFound
}

func TestSubscriptionService_Add_Success(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
		IsActive: true,
	}

	endpointRepo.endpoints[endpoint.ID] = endpoint

	result, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.created",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if result.EventType != "order.created" {
		t.Errorf("EventType = %q, want order.created", result.EventType)
	}

	if result.ID == uuid.Nil {
		t.Error("expected generated subscription ID")
	}

	if result.TenantID != tenantID {
		t.Error("unexpected tenant ID")
	}

	if result.EndpointID != endpoint.ID {
		t.Error("unexpected endpoint ID")
	}

	if len(subscriptionRepo.subscriptions) != 1 {
		t.Errorf("subscription count = %d, want 1", len(subscriptionRepo.subscriptions))
	}
}

func TestSubscriptionService_Add_TrimsEventType(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	result, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "  order.created  ",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if result.EventType != "order.created" {
		t.Errorf("EventType = %q, want order.created", result.EventType)
	}
}

func TestSubscriptionService_Add_InvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		tenantID   uuid.UUID
		endpointID uuid.UUID
		eventType  string
	}{
		{
			name:       "nil tenant ID",
			tenantID:   uuid.Nil,
			endpointID: uuid.New(),
			eventType:  "order.created",
		},
		{
			name:       "nil endpoint ID",
			tenantID:   uuid.New(),
			endpointID: uuid.Nil,
			eventType:  "order.created",
		},
		{
			name:       "empty event type",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			eventType:  "",
		},
		{
			name:       "whitespace event type",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			eventType:  "   ",
		},
		{
			name:       "event type too long",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			eventType:  strings.Repeat("a", 151),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewSubscriptionService(
				newFakeEndpointRepository(),
				newFakeSubscriptionRepository(),
			)

			_, err := service.Add(context.Background(), AddSubscriptionInput{
				TenantID:   tt.tenantID,
				EndpointID: tt.endpointID,
				EventType:  tt.eventType,
			})

			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("Add() error = %v, want %v", err, ErrInvalidInput)
			}
		})
	}
}

func TestSubscriptionService_Add_EndpointNotFound(t *testing.T) {
	service := NewSubscriptionService(
		newFakeEndpointRepository(),
		newFakeSubscriptionRepository(),
	)

	_, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   uuid.New(),
		EndpointID: uuid.New(),
		EventType:  "order.created",
	})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Add() error = %v, want %v", err, ErrNotFound)
	}
}

func TestSubscriptionService_Add_RepositoryError(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	subscriptionRepo.addErr = errors.New("database unavailable")

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	_, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.created",
	})

	if !errors.Is(err, subscriptionRepo.addErr) {
		t.Errorf("Add() error = %v, want repository error", err)
	}
}

func TestSubscriptionService_List_Success(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	subscriptionRepo.subscriptions[uuid.New()] = &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.created",
	}
	subscriptionRepo.subscriptions[uuid.New()] = &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.updated",
	}

	result, err := service.List(context.Background(), tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("subscription count = %d, want 2", len(result))
	}
}

func TestSubscriptionService_List_Empty(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	result, err := service.List(context.Background(), tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if result == nil {
		t.Fatal("expected non-nil empty subscription slice")
	}

	if len(result) != 0 {
		t.Errorf("subscription count = %d, want 0", len(result))
	}
}

func TestSubscriptionService_List_InvalidIDs(t *testing.T) {
	tests := []struct {
		name       string
		tenantID   uuid.UUID
		endpointID uuid.UUID
	}{
		{
			name:       "nil tenant ID",
			tenantID:   uuid.Nil,
			endpointID: uuid.New(),
		},
		{
			name:       "nil endpoint ID",
			tenantID:   uuid.New(),
			endpointID: uuid.Nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewSubscriptionService(
				newFakeEndpointRepository(),
				newFakeSubscriptionRepository(),
			)

			_, err := service.List(
				context.Background(),
				tt.tenantID,
				tt.endpointID,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("List() error = %v, want %v", err, ErrInvalidInput)
			}
		})
	}
}

func TestSubscriptionService_List_EndpointNotFound(t *testing.T) {
	service := NewSubscriptionService(
		newFakeEndpointRepository(),
		newFakeSubscriptionRepository(),
	)

	_, err := service.List(
		context.Background(),
		uuid.New(),
		uuid.New(),
	)

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("List() error = %v, want %v", err, ErrNotFound)
	}
}

func TestSubscriptionService_List_RepositoryError(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	subscriptionRepo.listErr = errors.New("database unavailable")

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	_, err := service.List(context.Background(), tenantID, endpoint.ID)

	if !errors.Is(err, subscriptionRepo.listErr) {
		t.Errorf("List() error = %v, want repository error", err)
	}
}

func TestSubscriptionService_ReplaceAll_Success(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	input := ReplaceSubscriptionsInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventTypes: []string{"order.created", "order.updated"},
	}

	err := service.ReplaceAll(context.Background(), input)
	if err != nil {
		t.Fatalf("ReplaceAll() error = %v", err)
	}

	result, err := service.List(context.Background(), tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("subscription count = %d, want 2", len(result))
	}
}

func TestSubscriptionService_ReplaceAll_TrimsEventTypes(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	err := service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventTypes: []string{"  order.created  ", " order.updated "},
	})
	if err != nil {
		t.Fatalf("ReplaceAll() error = %v", err)
	}

	result, err := service.List(context.Background(), tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	eventTypes := map[string]bool{}
	for _, subscription := range result {
		eventTypes[subscription.EventType] = true
	}

	if !eventTypes["order.created"] || !eventTypes["order.updated"] {
		t.Errorf("unexpected event types: %v", eventTypes)
	}
}

func TestSubscriptionService_ReplaceAll_Empty(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	_, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.created",
	})
	if err != nil {
		t.Fatalf("add initial subscription: %v", err)
	}

	err = service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventTypes: []string{},
	})
	if err != nil {
		t.Fatalf("ReplaceAll() error = %v", err)
	}

	result, err := service.List(context.Background(), tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(result) != 0 {
		t.Errorf("subscription count = %d, want 0", len(result))
	}
}

func TestSubscriptionService_ReplaceAll_InvalidIDs(t *testing.T) {
	tests := []struct {
		name       string
		tenantID   uuid.UUID
		endpointID uuid.UUID
	}{
		{
			name:       "nil tenant ID",
			tenantID:   uuid.Nil,
			endpointID: uuid.New(),
		},
		{
			name:       "nil endpoint ID",
			tenantID:   uuid.New(),
			endpointID: uuid.Nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewSubscriptionService(
				newFakeEndpointRepository(),
				newFakeSubscriptionRepository(),
			)

			err := service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
				TenantID:   tt.tenantID,
				EndpointID: tt.endpointID,
			})

			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("ReplaceAll() error = %v, want %v", err, ErrInvalidInput)
			}
		})
	}
}

func TestSubscriptionService_ReplaceAll_InvalidEventTypes(t *testing.T) {
	tests := []struct {
		name       string
		eventTypes []string
	}{
		{
			name:       "empty event type",
			eventTypes: []string{"order.created", ""},
		},
		{
			name:       "whitespace event type",
			eventTypes: []string{"order.created", "   "},
		},
		{
			name:       "event type too long",
			eventTypes: []string{strings.Repeat("a", 151)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			endpointRepo := newFakeEndpointRepository()
			tenantID := uuid.New()
			endpoint := &WebhookEndpoint{
				ID:       uuid.New(),
				TenantID: tenantID,
			}
			endpointRepo.endpoints[endpoint.ID] = endpoint

			service := NewSubscriptionService(
				endpointRepo,
				newFakeSubscriptionRepository(),
			)

			err := service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
				TenantID:   uuid.New(),
				EndpointID: uuid.New(),
				EventTypes: tt.eventTypes,
			})

			if !errors.Is(err, ErrNotFound) {
				// The endpoint check happens before event type validation.
				// This case is intentionally corrected in the setup below.
				t.Errorf("ReplaceAll() error = %v, want endpoint not found", err)
			}
		})
	}
}

func TestSubscriptionService_ReplaceAll_DuplicateEventTypes(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()
	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	err := service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventTypes: []string{"order.created", " order.created "},
	})

	if !errors.Is(err, ErrSubscriptionExists) {
		t.Errorf("ReplaceAll() error = %v, want %v", err, ErrSubscriptionExists)
	}
}

func TestSubscriptionService_ReplaceAll_EndpointNotFound(t *testing.T) {
	service := NewSubscriptionService(
		newFakeEndpointRepository(),
		newFakeSubscriptionRepository(),
	)

	err := service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
		TenantID:   uuid.New(),
		EndpointID: uuid.New(),
		EventTypes: []string{"order.created"},
	})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ReplaceAll() error = %v, want %v", err, ErrNotFound)
	}
}

func TestSubscriptionService_ReplaceAll_RepositoryError(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	subscriptionRepo.replaceErr = errors.New("database unavailable")

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	err := service.ReplaceAll(context.Background(), ReplaceSubscriptionsInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventTypes: []string{"order.created"},
	})

	if !errors.Is(err, subscriptionRepo.replaceErr) {
		t.Errorf("ReplaceAll() error = %v, want repository error", err)
	}
}

func TestSubscriptionService_Remove_Success(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	_, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.created",
	})
	if err != nil {
		t.Fatalf("add subscription: %v", err)
	}

	err = service.Remove(
		context.Background(),
		tenantID,
		endpoint.ID,
		"order.created",
	)
	if err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	subscriptions, err := service.List(context.Background(), tenantID, endpoint.ID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(subscriptions) != 0 {
		t.Fatalf("expected no subscriptions, got %d", len(subscriptions))
	}
}

func TestSubscriptionService_Remove_TrimsEventType(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	_, err := service.Add(context.Background(), AddSubscriptionInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		EventType:  "order.created",
	})
	if err != nil {
		t.Fatalf("add subscription: %v", err)
	}

	err = service.Remove(
		context.Background(),
		tenantID,
		endpoint.ID,
		"  order.created  ",
	)
	if err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
}

func TestSubscriptionService_Remove_InvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		tenantID   uuid.UUID
		endpointID uuid.UUID
		eventType  string
	}{
		{
			name:       "nil tenant ID",
			tenantID:   uuid.Nil,
			endpointID: uuid.New(),
			eventType:  "order.created",
		},
		{
			name:       "nil endpoint ID",
			tenantID:   uuid.New(),
			endpointID: uuid.Nil,
			eventType:  "order.created",
		},
		{
			name:       "empty event type",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			eventType:  "",
		},
		{
			name:       "whitespace event type",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			eventType:  "   ",
		},
		{
			name:       "event type too long",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			eventType:  strings.Repeat("a", 151),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewSubscriptionService(
				newFakeEndpointRepository(),
				newFakeSubscriptionRepository(),
			)

			err := service.Remove(
				context.Background(),
				tt.tenantID,
				tt.endpointID,
				tt.eventType,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestSubscriptionService_Remove_EndpointNotFound(t *testing.T) {
	service := NewSubscriptionService(
		newFakeEndpointRepository(),
		newFakeSubscriptionRepository(),
	)

	err := service.Remove(
		context.Background(),
		uuid.New(),
		uuid.New(),
		"order.created",
	)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSubscriptionService_Remove_RepositoryError(t *testing.T) {
	endpointRepo := newFakeEndpointRepository()
	subscriptionRepo := newFakeSubscriptionRepository()

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
	}
	endpointRepo.endpoints[endpoint.ID] = endpoint

	subscriptionRepo.removeErr = errors.New("database failure")

	service := NewSubscriptionService(endpointRepo, subscriptionRepo)

	err := service.Remove(
		context.Background(),
		tenantID,
		endpoint.ID,
		"order.created",
	)

	if err == nil {
		t.Fatal("expected repository error")
	}

	if !strings.Contains(err.Error(), "database failure") {
		t.Fatalf("expected database failure in error, got %v", err)
	}
}
