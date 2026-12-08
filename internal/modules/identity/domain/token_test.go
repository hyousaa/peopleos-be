package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestTokenIs32RandomBytes(t *testing.T) {
	raw, _, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 32 {
		t.Fatalf("token bytes = %d", len(decoded))
	}
}

func TestTokenHashIsSHA256(t *testing.T) {
	raw, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(raw))
	if string(hash) != string(want[:]) {
		t.Fatal("hash is not SHA-256 of the raw token")
	}
}

func TestTokensAreUnique(t *testing.T) {
	first, _, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two tokens must differ")
	}
}
