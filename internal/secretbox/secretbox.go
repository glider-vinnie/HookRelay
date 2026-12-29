// Package secretbox encrypts endpoint secrets using AES-256-GCM.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

type Box struct{ aead cipher.AEAD }

// New accepts a base64-encoded 32-byte application key.
func New(encoded string) (*Box, error) {
	key, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, errors.New("HOOKRELAY_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.New("initialize secret encryption")
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("initialize secret encryption")
	}
	return &Box{aead: aead}, nil
}

// Encrypt prefixes a fresh nonce to the authenticated ciphertext.
func (b *Box) Encrypt(plaintext, associatedData []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, errors.New("generate encryption nonce")
	}
	return b.aead.Seal(nonce, nonce, plaintext, associatedData), nil
}

// Decrypt authenticates ciphertext and its associated data.
func (b *Box) Decrypt(encoded, associatedData []byte) ([]byte, error) {
	if len(encoded) < b.aead.NonceSize()+b.aead.Overhead() {
		return nil, errors.New("invalid encrypted secret")
	}
	plaintext, err := b.aead.Open(nil, encoded[:b.aead.NonceSize()], encoded[b.aead.NonceSize():], associatedData)
	if err != nil {
		return nil, errors.New("invalid encrypted secret")
	}
	return plaintext, nil
}
