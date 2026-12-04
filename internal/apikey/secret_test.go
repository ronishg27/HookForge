package apikey

import "testing"

func TestGenerateRawKey(t *testing.T) {
	first, err := generateRawKey()
	if err != nil {
		t.Fatalf("generate first key: %v", err)
	}

	second, err := generateRawKey()
	if err != nil {
		t.Fatalf("generate second key: %v", err)
	}

	if !isValidKeyFormat(first) {
		t.Fatal("generated key has invalid format")
	}

	if len(first) != 51 {
		t.Fatalf("expected key length 51, got %d", len(first))
	}

	if first == second {
		t.Fatal("generated keys should be unique")
	}
}

func TestHashKey(t *testing.T) {
	rawKey := "hf_live_example"

	first := hashKey(rawKey)
	second := hashKey(rawKey)

	if first != second {
		t.Fatal("same input should produce the same hash")
	}

	if first == rawKey {
		t.Fatal("hash should not equal raw key")
	}

	if len(first) != 64 {
		t.Fatalf("expected SHA-256 hex hash length 64, got %d", len(first))
	}
}

func TestExtractKeyPrefix(t *testing.T) {
	rawKey := "hf_live_12345678abcdefghijklmnopqrstuvwxyz"

	got := extractKeyPrefix(rawKey)
	want := "hf_live_12345678"

	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestIsValidKeyFormat(t *testing.T) {
	validKey, err := generateRawKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	tests := []struct {
		name string
		key  string
		want bool
	}{
		{"valid key", validKey, true},
		{"wrong prefix", "hf_test_123456789", false},
		{"empty key", "", false},
		{"invalid encoding", "hf_live_!!!!", false},
		{"incorrect secret length", "hf_live_YWJj", false},
		{"extra characters", validKey + "extra", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidKeyFormat(tt.key); got != tt.want {
				t.Errorf("isValidKeyFormat() = %v, want %v", got, tt.want)
			}
		})
	}
}
