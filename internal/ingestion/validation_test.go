package ingestion

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func validIngestInput() *IngestEventInput {
	return &IngestEventInput{
		TenantID:       uuid.New(),
		EventType:      "order.created",
		Payload:        json.RawMessage(`{"order_id":"order-123","amount":2500}`),
		IdempotencyKey: "order-123-created",
	}
}

func TestValidateInput_Success(t *testing.T) {
	input := validIngestInput()

	hash, err := validateInput(input)
	if err != nil {
		t.Fatalf("validateInput() error = %v", err)
	}

	if len(hash) != 32 {
		t.Errorf("hash length = %d, want 32", len(hash))
	}

	if input.EventType != "order.created" {
		t.Errorf("EventType = %q, want %q", input.EventType, "order.created")
	}
}

func TestValidateInput_NormalizesFields(t *testing.T) {
	input := validIngestInput()
	input.EventType = "  order.created  "
	input.IdempotencyKey = "  order-123-created  "

	_, err := validateInput(input)
	if err != nil {
		t.Fatalf("validateInput() error = %v", err)
	}

	if input.EventType != "order.created" {
		t.Errorf("EventType = %q, want trimmed value", input.EventType)
	}

	if input.IdempotencyKey != "order-123-created" {
		t.Errorf("IdempotencyKey = %q, want trimmed value", input.IdempotencyKey)
	}
}

func TestValidateInput_SemanticallyEquivalentPayloads(t *testing.T) {
	first := validIngestInput()
	first.Payload = json.RawMessage(`{"order_id":"order-123","amount":2500}`)

	second := validIngestInput()
	second.TenantID = first.TenantID
	second.Payload = json.RawMessage(`{ "amount": 2500, "order_id": "order-123" }`)

	firstHash, err := validateInput(first)
	if err != nil {
		t.Fatalf("validate first input: %v", err)
	}

	secondHash, err := validateInput(second)
	if err != nil {
		t.Fatalf("validate second input: %v", err)
	}

	if string(firstHash) != string(secondHash) {
		t.Error("equivalent payloads produced different hashes")
	}
}

func TestValidateInput_DifferentEventTypeProducesDifferentHash(t *testing.T) {
	first := validIngestInput()
	second := validIngestInput()
	second.TenantID = first.TenantID
	second.EventType = "order.updated"

	firstHash, err := validateInput(first)
	if err != nil {
		t.Fatal(err)
	}

	secondHash, err := validateInput(second)
	if err != nil {
		t.Fatal(err)
	}

	if string(firstHash) == string(secondHash) {
		t.Error("different event types produced identical hashes")
	}
}

func TestValidateInput_InvalidInputs(t *testing.T) {
	tests := []struct {
		name  string
		input *IngestEventInput
	}{
		{
			name:  "nil input",
			input: nil,
		},
		{
			name: "missing tenant ID",
			input: &IngestEventInput{
				EventType: "order.created",
				Payload:   json.RawMessage(`{}`),
			},
		},
		{
			name: "empty event type",
			input: &IngestEventInput{
				TenantID: uuid.New(),
				Payload:  json.RawMessage(`{}`),
			},
		},
		{
			name: "event type too long",
			input: &IngestEventInput{
				TenantID:  uuid.New(),
				EventType: string(make([]byte, maxEventTypeLength+1)),
				Payload:   json.RawMessage(`{}`),
			},
		},
		{
			name: "invalid JSON",
			input: &IngestEventInput{
				TenantID:  uuid.New(),
				EventType: "order.created",
				Payload:   json.RawMessage(`{"order_id":`),
			},
		},
		{
			name: "JSON array",
			input: &IngestEventInput{
				TenantID:  uuid.New(),
				EventType: "order.created",
				Payload:   json.RawMessage(`[]`),
			},
		},
		{
			name: "JSON null",
			input: &IngestEventInput{
				TenantID:  uuid.New(),
				EventType: "order.created",
				Payload:   json.RawMessage(`null`),
			},
		},
		{
			name: "multiple JSON values",
			input: &IngestEventInput{
				TenantID:  uuid.New(),
				EventType: "order.created",
				Payload:   json.RawMessage(`{} {}`),
			},
		},
		{
			name: "idempotency key too long",
			input: &IngestEventInput{
				TenantID:       uuid.New(),
				EventType:      "order.created",
				Payload:        json.RawMessage(`{}`),
				IdempotencyKey: string(make([]byte, maxIdempotencyKeyLength+1)),
			},
		},
		{
			name: "payload exceeds maximum size",
			input: &IngestEventInput{
				TenantID:  uuid.New(),
				EventType: "order.created",
				// Create a JSON object that exceeds maxPayloadSize.
				// Use a key with a long string value.
				Payload: json.RawMessage(fmt.Sprintf(`{"data":%s}`, strconv.Quote(string(make([]byte, maxPayloadSize))))),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := validateInput(tt.input)
			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("validateInput() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestValidateInput_PayloadAtExactLimit(t *testing.T) {
	// Create a JSON object that serializes to exactly maxPayloadSize bytes.
	// Use a simple character that doesn't need escaping in JSON.
	// Structure: {"d":"xxx..."} where "d" is a short key name.
	// Overhead: {"d":""} = 8 bytes. So content = maxPayloadSize - 8.
	contentSize := maxPayloadSize - len(`{"d":""}`)
	payload := json.RawMessage(fmt.Sprintf(`{"d":%s}`, strconv.Quote(strings.Repeat("x", contentSize))))

	if len(payload) != maxPayloadSize {
		t.Fatalf("test setup error: payload size = %d, want %d", len(payload), maxPayloadSize)
	}

	input := &IngestEventInput{
		TenantID:  uuid.New(),
		EventType: "order.created",
		Payload:   payload,
	}

	_, err := validateInput(input)
	if err != nil {
		t.Errorf("validateInput() error = %v, want nil for payload at exact limit", err)
	}
}
