// Package apikey creates and validates HookRelay API keys.
package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

const (
	Prefix       = "hr_live_"
	randomBytes  = 32
	prefixLength = len(Prefix) + 8
)

// Generate creates an API key with cryptographically secure entropy.
func Generate() (string, error) {
	material := make([]byte, randomBytes)
	if _, err := rand.Read(material); err != nil {
		return "", errors.New("generate API key material")
	}

	return Prefix + base64.RawURLEncoding.EncodeToString(material), nil
}

// Hash returns the SHA-256 lookup hash of a complete API key.
func Hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// IdentificationPrefix returns a short, non-secret identifier for a key.
func IdentificationPrefix(key string) string {
	if len(key) <= prefixLength {
		return key
	}

	return key[:prefixLength]
}

// Valid reports whether key has the expected format and sufficient entropy.
func Valid(key string) bool {
	if !strings.HasPrefix(key, Prefix) {
		return false
	}

	material, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(key, Prefix))
	return err == nil && len(material) >= randomBytes
}
