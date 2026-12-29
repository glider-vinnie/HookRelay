package signing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"testing"
	"time"
)

func TestGenerateSecret(t *testing.T) {
	a, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(a)
	if err != nil || len(raw) != 32 || a == b {
		t.Fatal("invalid generated secret")
	}
}
func TestSignature(t *testing.T) {
	known, stamp := Prepare("key", []byte("abc"), time.Unix(0, 0))
	if stamp != "0" || known != "sha256=762c53aa1d60a3a4638b606618736c81fe179dc8b79da355075c5e7f6cb9fefd" {
		t.Fatal("known signature vector mismatch")
	}
	secret := "test-secret"
	payload := []byte("{\n \"x\": 1}")
	ts := time.Unix(1730000000, 0)
	signature, timestamp := Prepare(secret, payload, ts)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(append([]byte(timestamp+"."), payload...))
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if signature != want || !Verify(secret, payload, timestamp, signature) {
		t.Fatal("signature mismatch")
	}
	if Verify("wrong secret", payload, timestamp, signature) {
		t.Fatal("wrong secret accepted")
	}
	for _, v := range []struct {
		payload              []byte
		timestamp, signature string
	}{{[]byte(`{"x":1}`), timestamp, signature}, {payload, "1730000001", signature}, {payload, timestamp, "sha256=zz"}, {payload, timestamp, "invalid"}} {
		if Verify(secret, v.payload, v.timestamp, v.signature) {
			t.Fatal("tampering accepted")
		}
	}
	empty, stamp := Prepare(secret, nil, ts)
	if !Verify(secret, []byte{}, stamp, empty) {
		t.Fatal("empty payload failed")
	}
}
