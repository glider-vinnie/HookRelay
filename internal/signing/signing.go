// Package signing prepares and verifies timestamped webhook signatures.
package signing

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

const SignatureHeader = "X-HookRelay-Signature"
const TimestampHeader = "X-HookRelay-Timestamp"

// GenerateSecret returns 32 random bytes encoded with unpadded base64url.
func GenerateSecret() (string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", errors.New("generate signing secret")
	}
	return base64.RawURLEncoding.EncodeToString(secret[:]), nil
}

// Prepare signs the exact payload with a canonical Unix-seconds timestamp.
func Prepare(secret string, payload []byte, timestamp time.Time) (signature, timestampHeader string) {
	timestampHeader = strconv.FormatInt(timestamp.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestampHeader + "."))
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil)), timestampHeader
}

// Verify checks a canonical timestamp and signature; callers must enforce freshness and replay policy.
func Verify(secret string, payload []byte, timestampHeader, signature string) bool {
	seconds, err := strconv.ParseInt(timestampHeader, 10, 64)
	if err != nil || strconv.FormatInt(seconds, 10) != timestampHeader || !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	encoded := strings.TrimPrefix(signature, "sha256=")
	if len(encoded) != sha256.Size*2 || encoded != strings.ToLower(encoded) {
		return false
	}
	provided, err := hex.DecodeString(encoded)
	if err != nil {
		return false
	}
	expected, _ := Prepare(secret, payload, time.Unix(seconds, 0))
	expectedBytes, err := hex.DecodeString(strings.TrimPrefix(expected, "sha256="))
	return err == nil && hmac.Equal(expectedBytes, provided)
}
