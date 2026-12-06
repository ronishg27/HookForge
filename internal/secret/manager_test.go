package secret

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()

	key := bytes.Repeat([]byte{0x42}, masterKeySize)

	manager, err := NewManager(key)
	if err != nil {
		t.Fatalf("create secret manager: %v", err)
	}

	return manager
}

func TestNewManager_InvalidMasterKey(t *testing.T) {
	tests := []struct {
		name string
		key  []byte
	}{
		{"Empty", nil},
		{"TooShort", make([]byte, 31)},
		{"TooLong", make([]byte, 33)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewManager(tt.key)

			if !errors.Is(err, ErrInvalidMasterKey) {
				t.Fatalf("expected ErrInvalidMasterKey, got %v", err)
			}
		})
	}
}

func TestGenerateSecret(t *testing.T) {
	manager := newTestManager(t)

	first, err := manager.GenerateSecret()
	if err != nil {
		t.Fatalf("generate first secret: %v", err)
	}

	second, err := manager.GenerateSecret()
	if err != nil {
		t.Fatalf("generate second secret: %v", err)
	}

	if first == second {
		t.Fatal("expected independently generated secrets to differ")
	}

	if len(first) <= len(secretPrefix) {
		t.Fatal("generated secret is too short")
	}

	if first[:len(secretPrefix)] != secretPrefix {
		t.Errorf("expected secret prefix %q, got %q", secretPrefix, first)
	}

	raw := first[len(secretPrefix):]

	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("decode generated secret: %v", err)
	}

	if len(decoded) != secretSize {
		t.Errorf("expected %d random bytes, got %d", secretSize, len(decoded))
	}
}

func TestEncryptDecrypt(t *testing.T) {
	manager := newTestManager(t)

	tenantID := uuid.New()
	endpointID := uuid.New()

	plaintext, err := manager.GenerateSecret()
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}

	ciphertext, err := manager.Encrypt(plaintext, tenantID, endpointID)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}

	if len(ciphertext) == 0 {
		t.Fatal("expected encrypted secret")
	}

	if ciphertext[0] != ciphertextVersion {
		t.Errorf("expected ciphertext version %d, got %d",
			ciphertextVersion, ciphertext[0])
	}

	decrypted, err := manager.Decrypt(ciphertext, tenantID, endpointID)
	if err != nil {
		t.Fatalf("decrypt secret: %v", err)
	}

	if decrypted != plaintext {
		t.Error("decrypted secret does not match original")
	}
}

func TestEncrypt_ProducesDifferentCiphertexts(t *testing.T) {
	manager := newTestManager(t)

	tenantID := uuid.New()
	endpointID := uuid.New()
	plaintext := "whsec_test-secret"

	first, err := manager.Encrypt(plaintext, tenantID, endpointID)
	if err != nil {
		t.Fatalf("encrypt first secret: %v", err)
	}

	second, err := manager.Encrypt(plaintext, tenantID, endpointID)
	if err != nil {
		t.Fatalf("encrypt second secret: %v", err)
	}

	if bytes.Equal(first, second) {
		t.Fatal("expected different ciphertexts due to random nonces")
	}
}

func TestEncrypt_InvalidInput(t *testing.T) {
	manager := newTestManager(t)

	tests := []struct {
		name       string
		plaintext  string
		tenantID   uuid.UUID
		endpointID uuid.UUID
		expected   error
	}{
		{
			name:       "EmptySecret",
			tenantID:   uuid.New(),
			endpointID: uuid.New(),
			expected:   ErrInvalidSecret,
		},
		{
			name:       "NilTenantID",
			plaintext:  "whsec_test",
			endpointID: uuid.New(),
			expected:   ErrInvalidContext,
		},
		{
			name:      "NilEndpointID",
			plaintext: "whsec_test",
			tenantID:  uuid.New(),
			expected:  ErrInvalidContext,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := manager.Encrypt(
				tt.plaintext,
				tt.tenantID,
				tt.endpointID,
			)

			if !errors.Is(err, tt.expected) {
				t.Fatalf("expected %v, got %v", tt.expected, err)
			}
		})
	}
}

func TestDecrypt_WrongTenant(t *testing.T) {
	manager := newTestManager(t)

	tenantID := uuid.New()
	endpointID := uuid.New()

	ciphertext, err := manager.Encrypt(
		"whsec_test",
		tenantID,
		endpointID,
	)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}

	_, err = manager.Decrypt(ciphertext, uuid.New(), endpointID)

	if !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext, got %v", err)
	}
}

func TestDecrypt_WrongEndpoint(t *testing.T) {
	manager := newTestManager(t)

	tenantID := uuid.New()
	endpointID := uuid.New()

	ciphertext, err := manager.Encrypt(
		"whsec_test",
		tenantID,
		endpointID,
	)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}

	_, err = manager.Decrypt(ciphertext, tenantID, uuid.New())

	if !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext, got %v", err)
	}
}

func TestDecrypt_TamperedCiphertext(t *testing.T) {
	manager := newTestManager(t)

	ciphertext, err := manager.Encrypt(
		"whsec_test",
		uuid.New(),
		uuid.New(),
	)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}

	tampered := append([]byte(nil), ciphertext...)
	tampered[len(tampered)-1] ^= 0x01

	_, err = manager.Decrypt(
		tampered,
		// These IDs are deliberately not the original context.
		uuid.New(),
		uuid.New(),
	)

	if !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext, got %v", err)
	}
}

func TestDecrypt_InvalidCiphertext(t *testing.T) {
	manager := newTestManager(t)

	tests := []struct {
		name       string
		ciphertext []byte
	}{
		{"Empty", nil},
		{"UnknownVersion", []byte{99}},
		{"Truncated", []byte{ciphertextVersion, 1, 2, 3}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := manager.Decrypt(
				tt.ciphertext,
				uuid.New(),
				uuid.New(),
			)

			if !errors.Is(err, ErrInvalidCiphertext) {
				t.Fatalf("expected ErrInvalidCiphertext, got %v", err)
			}
		})
	}
}
