package ingestion

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	maxEventTypeLength      = 150
	maxIdempotencyKeyLength = 255
	maxPayloadSize          = 256 * 1024 // 256 KiB
)

func validateInput(input *IngestEventInput) ([]byte, error) {
	if input == nil {
		return nil, fmt.Errorf("%w: input is required", ErrInvalidInput)
	}

	if input.TenantID == uuid.Nil {
		return nil, fmt.Errorf("%w: tenant ID is required", ErrInvalidInput)
	}

	input.EventType = strings.TrimSpace(input.EventType)

	if input.EventType == "" || !utf8.ValidString(input.EventType) {
		return nil, fmt.Errorf("%w: event type is required", ErrInvalidInput)
	}

	if utf8.RuneCountInString(input.EventType) > maxEventTypeLength {
		return nil, fmt.Errorf("%w: event type exceeds maximum length of %d characters", ErrInvalidInput, maxEventTypeLength)
	}

	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)

	if !utf8.ValidString(input.IdempotencyKey) {
		return nil, fmt.Errorf("%w: invalid idempotency key", ErrInvalidInput)
	}

	if utf8.RuneCountInString(input.IdempotencyKey) > maxIdempotencyKeyLength {
		return nil, fmt.Errorf("%w: idempotency key exceeds %d characters", ErrInvalidInput, maxIdempotencyKeyLength)
	}

	if len(input.Payload) > maxPayloadSize {
		return nil, fmt.Errorf("%w: payload exceeds maximum size of %d bytes", ErrInvalidInput, maxPayloadSize)
	}

	payload, err := canonicalizePayload(input.Payload)
	if err != nil {
		return nil, err
	}

	hashInput, err := json.Marshal(struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}{
		EventType: input.EventType,
		Payload:   payload,
	})

	if err != nil {
		return nil, fmt.Errorf("%w: could not normalize event request", ErrInvalidInput)
	}

	hash := sha256.Sum256(hashInput)
	return hash[:], nil

}

// canonicalizePayload validates and normalizes a JSON payload.
// It ensures the payload is non-empty, contains exactly one valid JSON value,
// and has a JSON object as its top-level structure. It then marshals the
// decoded object into a normalized JSON representation, preserving numeric
// precision using json.Number. Returns the canonicalized payload or an error
// if validation or normalization fails.
func canonicalizePayload(payload json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil, fmt.Errorf("%w: payload is required", ErrInvalidInput)
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("%w: payload must be valid JSON", ErrInvalidInput)
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, fmt.Errorf("%w: payload must be a JSON object", ErrInvalidInput)
	}

	// Reject trailing JSON values or other content.
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("%w: payload must contain exactly one JSON value", ErrInvalidInput)
	}

	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("%w: could not normalize payload", ErrInvalidInput)
	}

	return canonical, nil

}
