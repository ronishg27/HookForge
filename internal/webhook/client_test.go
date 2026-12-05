package webhook

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBuildHTTPRequest(t *testing.T) {
	eventID := uuid.New()
	deliveryID := uuid.New()
	createdAt := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	secret := []byte("test-secret")
	timestamp := int64(1796464800)

	input := DeliveryRequest{
		EndpointURL: "https://example.com/webhook",
		EventID:     eventID,
		DeliveryID:  deliveryID,
		EventType:   "order.created",
		CreatedAt:   createdAt,
		Payload:     []byte(`{"order_id":"order-123"}`),
		Secret:      secret,
	}

	req, err := BuildHTTPRequest(context.Background(), input, timestamp)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	if req.Method != http.MethodPost {
		t.Errorf("expected POST, got %s", req.Method)
	}

	if req.URL.String() != input.EndpointURL {
		t.Errorf("unexpected URL: %s", req.URL.String())
	}

	expectedHeaders := map[string]string{
		"Content-Type":            "application/json",
		"User-Agent":              userAgent,
		"X-HookForge-Event-ID":    eventID.String(),
		"X-HookForge-Delivery-ID": deliveryID.String(),
		"X-HookForge-Event-Type":  "order.created",
		"X-HookForge-Timestamp":   "1796464800",
	}

	for name, expected := range expectedHeaders {
		if got := req.Header.Get(name); got != expected {
			t.Errorf("header %s: expected %q, got %q", name, expected, got)
		}
	}

	body := make([]byte, req.ContentLength)
	if _, err := req.Body.Read(body); err != nil {
		t.Fatalf("read request body: %v", err)
	}

	var envelope EventEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode payload: %v", err)
	}

	if envelope.ID != eventID {
		t.Errorf("expected event ID %s, got %s", eventID, envelope.ID)
	}

	if envelope.Type != input.EventType {
		t.Errorf("expected event type %q, got %q", input.EventType, envelope.Type)
	}

	if !envelope.CreatedAt.Equal(createdAt) {
		t.Errorf("unexpected creation time: %v", envelope.CreatedAt)
	}

	expectedSignature, err := SignPayload(secret, timestamp, body)
	if err != nil {
		t.Fatalf("calculate expected signature: %v", err)
	}

	if got := req.Header.Get("X-HookForge-Signature"); got != expectedSignature {
		t.Errorf("expected signature %q, got %q", expectedSignature, got)
	}
}

func TestBuildHTTPRequest_InvalidInputs(t *testing.T) {
	valid := DeliveryRequest{
		EndpointURL: "https://example.com/webhook",
		EventID:     uuid.New(),
		DeliveryID:  uuid.New(),
		EventType:   "order.created",
		CreatedAt:   time.Now(),
		Payload:     []byte(`{"order_id":"123"}`),
		Secret:      []byte("secret"),
	}

	tests := []struct {
		name   string
		modify func(*DeliveryRequest)
	}{
		{
			name: "MissingEventID",
			modify: func(input *DeliveryRequest) {
				input.EventID = uuid.Nil
			},
		},
		{
			name: "MissingDeliveryID",
			modify: func(input *DeliveryRequest) {
				input.DeliveryID = uuid.Nil
			},
		},
		{
			name: "EmptyEventType",
			modify: func(input *DeliveryRequest) {
				input.EventType = ""
			},
		},
		{
			name: "MissingSecret",
			modify: func(input *DeliveryRequest) {
				input.Secret = nil
			},
		},
		{
			name: "InvalidURL",
			modify: func(input *DeliveryRequest) {
				input.EndpointURL = "file:///etc/passwd"
			},
		},
		{
			name: "URLWithCredentials",
			modify: func(input *DeliveryRequest) {
				input.EndpointURL = "https://user:password@example.com/webhook"
			},
		},
		{
			name: "InvalidPayload",
			modify: func(input *DeliveryRequest) {
				input.Payload = []byte(`invalid-json`)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := valid
			tt.modify(&input)

			_, err := BuildHTTPRequest(
				context.Background(),
				input,
				1796464800,
			)

			if err == nil {
				t.Fatal("expected request construction error")
			}
		})
	}
}

func TestBuildHTTPRequest_FragmentRejected(t *testing.T) {
	input := DeliveryRequest{
		EndpointURL: "https://example.com/webhook#fragment",
		EventID:     uuid.New(),
		DeliveryID:  uuid.New(),
		EventType:   "order.created",
		CreatedAt:   time.Now(),
		Payload:     []byte(`{"id":"123"}`),
		Secret:      []byte("secret"),
	}

	_, err := BuildHTTPRequest(context.Background(), input, 1796464800)
	if err == nil {
		t.Fatal("expected URL fragment to be rejected")
	}
}

func TestBuildHTTPRequest_InvalidTimestamp(t *testing.T) {
	input := DeliveryRequest{
		EndpointURL: "https://example.com/webhook",
		EventID:     uuid.New(),
		DeliveryID:  uuid.New(),
		EventType:   "order.created",
		CreatedAt:   time.Now(),
		Payload:     []byte(`{"id":"123"}`),
		Secret:      []byte("secret"),
	}

	_, err := BuildHTTPRequest(context.Background(), input, 0)
	if err == nil {
		t.Fatal("expected invalid timestamp error")
	}
}
