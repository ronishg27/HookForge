package endpoint

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	Create(ctx context.Context, endpoint *WebhookEndpoint) error

	GetByID(ctx context.Context,
		tenantID, endpointID uuid.UUID,
	) (*WebhookEndpoint, error)

	ListByTenantID(
		ctx context.Context,
		tenantID uuid.UUID,
	) ([]WebhookEndpoint, error)

	Update(ctx context.Context,
		endpoint *WebhookEndpoint,
	) error

	Deactivate(ctx context.Context,
		tenantID, endpointID uuid.UUID,
	) error
}
