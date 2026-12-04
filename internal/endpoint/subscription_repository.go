package endpoint

import (
	"context"

	"github.com/google/uuid"
)

type SubscriptionRepository interface {
	Add(
		ctx context.Context,
		subscription *EndpointSubscription,
	) error

	ListByEndpointID(
		ctx context.Context,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
	) ([]EndpointSubscription, error)

	ReplaceAll(
		ctx context.Context,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
		eventTypes []string,
	) error

	Remove(
		ctx context.Context,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
		eventType string,
	) error
}
