package secretbox

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestEncryption(t *testing.T) {
	for _, invalid := range []string{"", "bad", base64.StdEncoding.EncodeToString(make([]byte, 31))} {
		if _, err := New(invalid); err == nil {
			t.Fatal("invalid key accepted")
		}
	}
	box, err := New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	first, err := box.Encrypt([]byte("test secret"), []byte("tenant:endpoint"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := box.Encrypt([]byte("test secret"), []byte("tenant:endpoint"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("nonce reused")
	}
	plain, err := box.Decrypt(first, []byte("tenant:endpoint"))
	if err != nil || string(plain) != "test secret" {
		t.Fatal("roundtrip failed")
	}
	if _, err := box.Decrypt(first, []byte("other tenant")); err == nil {
		t.Fatal("incorrect associated data accepted")
	}
	first[len(first)-1] ^= 1
	if _, err := box.Decrypt(first, []byte("tenant:endpoint")); err == nil {
		t.Fatal("tampering accepted")
	}
	if _, err := box.Decrypt([]byte{1}, nil); err == nil {
		t.Fatal("short nonce accepted")
	}
}
