package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

const (
	keyPrefix          = "hf_live_"
	randomSecretLength = 32
	displayPrefixSize  = 16
)

// generateRawKey creates a cryptographically random API key
func generateRawKey() (string, error) {
	secret := make([]byte, randomSecretLength)

	if _, err := rand.Read(secret); err != nil {
		return "", err
	}

	encoded := base64.RawURLEncoding.EncodeToString(secret)

	return keyPrefix + encoded, nil
}

// hashKey returns the SHA-256 hash of an API key
func hashKey(rawKey string) string {
	hash := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(hash[:])
}

// extractKeyPrefix returns the non-secret display prefix
func extractKeyPrefix(rawKey string) string {
	if len(rawKey) < displayPrefixSize {
		return rawKey
	}

	return rawKey[:displayPrefixSize]
}

// isValidKeyFormat checks the structure of an API key.
func isValidKeyFormat(rawKey string) bool {
	if !strings.HasPrefix(rawKey, keyPrefix) {
		return false
	}

	encodedSecret := strings.TrimPrefix(rawKey, keyPrefix)

	secret, err := base64.RawURLEncoding.DecodeString(encodedSecret)
	if err != nil {
		return false
	}

	if len(secret) != randomSecretLength {
		return false
	}

	return base64.RawURLEncoding.EncodeToString(secret) == encodedSecret
}
