package ingestion

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type IngestEventInput struct {
	TenantID       uuid.UUID
	EventType      string
	Payload        json.RawMessage
	IdempotencyKey string
}

type IngestEventResult struct {
	EventID           uuid.UUID
	EventType         string
	Status            string
	DeliveriesCreated int
	CreatedAt         time.Time
}
