package event

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	Create(ctx context.Context, event *Event) error

	GetByID(
		ctx context.Context,
		tenantID uuid.UUID,
		eventID uuid.UUID,
	) (*Event, error)

	GetByIdempotencyKey(
		ctx context.Context,
		tenantID uuid.UUID,
		idempotencyKey string,
	) (*Event, error)

	ListByTenantID(
		ctx context.Context,
		tenantID uuid.UUID,
	) ([]Event, error)
}
