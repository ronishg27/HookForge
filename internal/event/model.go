package event

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	EventType      string
	Payload        json.RawMessage
	IdempotencyKey *string
	RequestHash    []byte
	CreatedAt      time.Time
}
