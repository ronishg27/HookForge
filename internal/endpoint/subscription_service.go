package endpoint

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type SubscriptionService struct {
	endpointRepo     Repository
	subscriptionRepo SubscriptionRepository
}

func NewSubscriptionService(
	endpointRepo Repository,
	subscriptionRepo SubscriptionRepository,
) *SubscriptionService {
	return &SubscriptionService{
		endpointRepo:     endpointRepo,
		subscriptionRepo: subscriptionRepo,
	}
}

type AddSubscriptionInput struct {
	TenantID   uuid.UUID
	EndpointID uuid.UUID
	EventType  string
}

type ReplaceSubscriptionsInput struct {
	TenantID   uuid.UUID
	EndpointID uuid.UUID
	EventTypes []string
}

func (s *SubscriptionService) Add(
	ctx context.Context,
	input AddSubscriptionInput,
) (*EndpointSubscription, error) {

	if input.TenantID == uuid.Nil || input.EndpointID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	eventType := strings.TrimSpace(input.EventType)

	if eventType == "" || len([]rune(eventType)) > 150 {
		return nil, ErrInvalidInput
	}

	_, err := s.endpointRepo.GetByID(
		ctx,
		input.TenantID,
		input.EndpointID,
	)

	if err != nil {
		return nil, fmt.Errorf("get endpoint for subscription: %w", err)

	}

	subscription := &EndpointSubscription{
		ID:         uuid.New(),
		TenantID:   input.TenantID,
		EndpointID: input.EndpointID,
		EventType:  eventType,
	}

	if err := s.subscriptionRepo.Add(ctx, subscription); err != nil {
		return nil, fmt.Errorf("add endpoint subscription: %w", err)
	}

	return subscription, nil
}

func (s *SubscriptionService) List(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) ([]EndpointSubscription, error) {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	_, err := s.endpointRepo.GetByID(
		ctx, tenantID, endpointID,
	)

	if err != nil {
		return nil, fmt.Errorf("get endpoint for subscription list: %w", err)
	}

	subscriptions, err := s.subscriptionRepo.ListByEndpointID(ctx, tenantID, endpointID)

	if err != nil {
		return nil, fmt.Errorf("list endpoint subscriptions: %w", err)
	}

	return subscriptions, nil

}

func (s *SubscriptionService) ReplaceAll(
	ctx context.Context,
	input ReplaceSubscriptionsInput,
) error {
	if input.TenantID == uuid.Nil || input.EndpointID == uuid.Nil {
		return ErrInvalidInput
	}

	_, err := s.endpointRepo.GetByID(
		ctx,
		input.TenantID,
		input.EndpointID,
	)
	if err != nil {
		return fmt.Errorf("get endpoint for subscription replacement: %w", err)
	}

	eventTypes := make([]string, 0, len(input.EventTypes))
	seen := make(map[string]struct{}, len(input.EventTypes))

	for _, rawEventType := range input.EventTypes {
		eventType := strings.TrimSpace(rawEventType)

		if eventType == "" || len([]rune(eventType)) > 150 {
			return ErrInvalidInput
		}

		if _, exists := seen[eventType]; exists {
			return ErrSubscriptionExists
		}

		seen[eventType] = struct{}{}
		eventTypes = append(eventTypes, eventType)
	}

	if err := s.subscriptionRepo.ReplaceAll(
		ctx,
		input.TenantID,
		input.EndpointID,
		eventTypes,
	); err != nil {
		return fmt.Errorf("replace endpoint subscriptions: %w", err)
	}

	return nil
}

func (s *SubscriptionService) Remove(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
	eventType string,
) error {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return ErrInvalidInput
	}

	eventType = strings.TrimSpace(eventType)
	if eventType == "" || len([]rune(eventType)) > 150 {
		return ErrInvalidInput
	}

	_, err := s.endpointRepo.GetByID(ctx, tenantID, endpointID)
	if err != nil {
		return fmt.Errorf("get endpoint for subscription removal: %w", err)
	}

	if err := s.subscriptionRepo.Remove(
		ctx,
		tenantID,
		endpointID,
		eventType,
	); err != nil {
		return fmt.Errorf("remove endpoint subscription: %w", err)
	}

	return nil
}
