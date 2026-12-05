package ingestion

import (
	"context"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/event"
)

type Transaction interface {
	GetEventByIdempotencyKey(
		ctx context.Context,
		tenantID uuid.UUID,
		key string,
	) (*event.Event, error)

	CreateEvent(
		ctx context.Context,
		e *event.Event,
	) error

	ListSubscribedEndpointIDs(
		ctx context.Context,
		tenantID uuid.UUID,
		eventType string,
	) ([]uuid.UUID, error)

	CreateDeliveries(
		ctx context.Context,
		tenantID uuid.UUID,
		eventID uuid.UUID,
		endpointIDs []uuid.UUID,
	) error

	CountDeliveries(
		ctx context.Context,
		tenantID uuid.UUID,
		eventID uuid.UUID,
	) (int, error)
}

type UnitOfWork interface {
	WithinTransaction(
		ctx context.Context,
		fn func(Transaction) error,
	) error
}
