package apikey

import (
	"strings"
	"testing"
)

func TestGenerateProducesUniqueValidKeys(t *testing.T) {
	first, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if first == second || !strings.HasPrefix(first, Prefix) || !Valid(first) {
		t.Fatal("generated keys must be unique and valid")
	}
	if len(IdentificationPrefix(first)) != prefixLength {
		t.Fatal("unexpected identification prefix length")
	}
}

func TestHashDoesNotContainRawKey(t *testing.T) {
	key, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	hash := Hash(key)
	if hash == key || strings.Contains(hash, key) || Hash(key) != hash {
		t.Fatal("hash must be deterministic and not contain raw key")
	}
}
