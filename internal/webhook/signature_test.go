package webhook

import (
	"testing"
)

func TestSignPayload(t *testing.T) {
	secret := []byte("test-secret")
	timestamp := int64(1735689600)
	body := []byte(`{"id":"evt_123"}`)

	signature, err := SignPayload(secret, timestamp, body)
	if err != nil {
		t.Fatalf("sign payload: %v", err)
	}

	expected := "v1=e5feef1a9c0208faa8c3920e18e9f6edc24db4ac3da87047fc77dfe96f225326"

	if signature != expected {
		t.Errorf("expected signature %q, got %q", expected, signature)
	}
}

func TestSignPayload_DifferentBodyProducesDifferentSignature(t *testing.T) {
	secret := []byte("test-secret")
	timestamp := int64(1735689600)

	first, err := SignPayload(secret, timestamp, []byte(`{"id":"evt_123"}`))
	if err != nil {
		t.Fatalf("sign first payload: %v", err)
	}

	second, err := SignPayload(secret, timestamp, []byte(`{"id":"evt_456"}`))
	if err != nil {
		t.Fatalf("sign second payload: %v", err)
	}

	if first == second {
		t.Error("expected different signatures for different bodies")
	}
}

func TestSignPayload_DifferentTimestampProducesDifferentSignature(t *testing.T) {
	secret := []byte("test-secret")
	body := []byte(`{"id":"evt_123"}`)

	first, err := SignPayload(secret, 1735689600, body)
	if err != nil {
		t.Fatalf("sign first payload: %v", err)
	}

	second, err := SignPayload(secret, 1735689601, body)
	if err != nil {
		t.Fatalf("sign second payload: %v", err)
	}

	if first == second {
		t.Error("expected different signatures for different timestamps")
	}
}

func TestSignPayload_InvalidInputs(t *testing.T) {
	tests := []struct {
		name      string
		secret    []byte
		timestamp int64
	}{
		{
			name:      "EmptySecret",
			secret:    nil,
			timestamp: 1735689600,
		},
		{
			name:      "ZeroTimestamp",
			secret:    []byte("test-secret"),
			timestamp: 0,
		},
		{
			name:      "NegativeTimestamp",
			secret:    []byte("test-secret"),
			timestamp: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := SignPayload(tt.secret, tt.timestamp, []byte(`{}`))

			if err == nil {
				t.Fatal("expected signing error")
			}
		})
	}
}
