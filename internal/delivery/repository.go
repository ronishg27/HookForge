package delivery

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Repository interface {
	Create(ctx context.Context, delivery *Delivery) error

	GetByID(
		ctx context.Context,
		tenantID uuid.UUID,
		deliveryID uuid.UUID,
	) (*Delivery, error)

	ListByTenantID(
		ctx context.Context,
		tenantID uuid.UUID,
		filters ListFilters,
	) ([]Delivery, error)

	ListByEventID(
		ctx context.Context,
		tenantID uuid.UUID,
		eventID uuid.UUID,
		filters ListFilters,
	) ([]Delivery, error)

	ListByEndpointID(
		ctx context.Context,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
		filters ListFilters,
	) ([]Delivery, error)

	ClaimReady(
		ctx context.Context,
		limit int,
		leaseDuration time.Duration,
	) ([]Delivery, error)

	RenewLease(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		leaseDuration time.Duration,
	) error

	MarkDelivered(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		completedAt time.Time,
	) error

	ScheduleRetry(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		nextAttemptAt time.Time,
	) error

	MarkFailed(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		completedAt time.Time,
	) error

	StartAttempt(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
	) (*DeliveryAttempt, error)

	CompleteAttempt(
		ctx context.Context,
		attemptID uuid.UUID,
		result AttemptResult,
	) error

	ListAttempts(
		ctx context.Context,
		tenantID uuid.UUID,
		deliveryID uuid.UUID,
	) ([]DeliveryAttempt, error)

	RecoverExpiredLeases(
		ctx context.Context,
		limit int,
		maxAttempts int,
	) (int, error)
}

type ListFilters struct {
	Status          *DeliveryStatus
	Limit           int
	CursorCreatedAt *time.Time
	CursorID        *uuid.UUID
}
