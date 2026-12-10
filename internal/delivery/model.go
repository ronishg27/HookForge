package delivery

import (
	"time"

	"github.com/google/uuid"
)

type DeliveryStatus string

const (
	StatusPending        DeliveryStatus = "pending"
	StatusProcessing     DeliveryStatus = "processing"
	StatusRetryScheduled DeliveryStatus = "retry_scheduled"
	StatusDelivered      DeliveryStatus = "delivered"
	StatusFailed         DeliveryStatus = "failed"
)

type Delivery struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	EventID            uuid.UUID
	EndpointID         uuid.UUID
	Status             DeliveryStatus
	AttemptCount       int
	NextAttemptAt      *time.Time
	LeaseToken         *uuid.UUID
	LeaseExpiresAt     *time.Time
	CompletedAt        *time.Time
	ReplayOfDeliveryID *uuid.UUID
	CreatedAt          time.Time
	UpdatedAt          time.Time
}
