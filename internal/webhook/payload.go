package webhook

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type EventEnvelope struct {
	ID        uuid.UUID       `json:"id"`
	Type      string          `json:"type"`
	CreatedAt time.Time       `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}

func BuildPayload(
	eventID uuid.UUID,
	eventType string,
	createdAt time.Time,
	payload json.RawMessage,
) ([]byte, error) {
	if eventID == uuid.Nil {
		return nil, fmt.Errorf("event ID is required")
	}

	if eventType == "" {
		return nil, fmt.Errorf("event type is required")
	}

	if createdAt.IsZero() {
		return nil, fmt.Errorf("event creation time is required")
	}

	if !json.Valid(payload) {
		return nil, fmt.Errorf("event payload must be valid JSON")
	}

	envelope := EventEnvelope{
		ID:        eventID,
		Type:      eventType,
		CreatedAt: createdAt.UTC(),
		Data:      payload,
	}

	body, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("marshal webhook payload: %w", err)
	}

	return body, nil
}
