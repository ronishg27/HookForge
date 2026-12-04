package endpoint

import (
	"time"

	"github.com/google/uuid"
)

type WebhookEndpoint struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	URL                    string
	Description            string
	SigningSecretEncrypted []byte
	IsActive               bool
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type EndpointSubscription struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	EndpointID uuid.UUID
	EventType  string
	CreatedAt  time.Time
}
