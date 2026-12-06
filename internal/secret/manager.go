package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
)

const (
	masterKeySize = 32
	secretSize    = 32
	secretPrefix  = "whsec_"

	ciphertextVersion byte = 1
)

var (
	ErrInvalidMasterKey  = errors.New("invalid encryption master key")
	ErrInvalidSecret     = errors.New("invalid signing secret")
	ErrInvalidContext    = errors.New("invalid secret encryption context")
	ErrInvalidCiphertext = errors.New("invalid encrypted secret")
)

type Manager struct {
	aead cipher.AEAD
}

func NewManager(masterKey []byte) (*Manager, error) {
	if len(masterKey) != masterKeySize {
		return nil, fmt.Errorf(
			"%w: expected %d bytes, go %d",
			ErrInvalidMasterKey,
			masterKeySize,
			len(masterKey),
		)
	}

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, fmt.Errorf("initialize AES encryption: %w", err)
	}

	aead, err := cipher.NewGCM(block)

	if err != nil {
		return nil, fmt.Errorf("initialize AES-GCM: %w", err)
	}

	return &Manager{
		aead: aead,
	}, nil
}

// GenerateSecret generates a random webhook signing secret.
// The plaintext value should be displayed only once.
func (m *Manager) GenerateSecret() (string, error) {
	raw := make([]byte, secretSize)

	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate signing secret: %w", err)
	}

	return secretPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// Encrypt encrypts a signing secret using AES-256-GCM.
// Tenant and endpoint IDs are authenticated as additional data.
func (m *Manager) Encrypt(plaintext string, tenantID, endpointID uuid.UUID) ([]byte, error) {
	if plaintext == "" {
		return nil, ErrInvalidSecret
	}

	aad, err := associatedData(tenantID, endpointID)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, m.aead.NonceSize())

	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate encryption nonce: %w", err)
	}

	// Store: version | nonce | authenticated ciphertext.
	result := make([]byte, 1, 1+len(nonce)+len(plaintext)+m.aead.Overhead())
	result[0] = ciphertextVersion

	result = append(result, nonce...)

	result = m.aead.Seal(
		result,
		nonce,
		[]byte(plaintext),
		aad,
	)

	return result, nil
}

// Decrypt decrypts a signing secret using its tenant and endpoint context.
func (m *Manager) Decrypt(
	ciphertext []byte,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) (string, error) {
	if len(ciphertext) == 0 || ciphertext[0] != ciphertextVersion {
		return "", ErrInvalidCiphertext
	}

	nonceSize := m.aead.NonceSize()

	if len(ciphertext) < 1+nonceSize+m.aead.Overhead() {
		return "", ErrInvalidCiphertext
	}

	aad, err := associatedData(tenantID, endpointID)
	if err != nil {
		return "", err
	}

	nonce := ciphertext[1 : 1+nonceSize]
	encrypted := ciphertext[1+nonceSize:]

	plaintext, err := m.aead.Open(
		nil,
		nonce,
		encrypted,
		aad,
	)
	if err != nil {
		return "", fmt.Errorf("%w: authentication failed", ErrInvalidCiphertext)
	}

	return string(plaintext), nil

}

func associatedData(
	tenantID, endpointID uuid.UUID,
) ([]byte, error) {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return nil, ErrInvalidContext
	}

	// Domain separation prevents this ciphertext from being
	// reused in another cryptographic context.
	aad := []byte("hookforge:webhook-signing-secret:v1:")

	aad = append(aad, tenantID[:]...)
	aad = append(aad, endpointID[:]...)

	return aad, nil
}
