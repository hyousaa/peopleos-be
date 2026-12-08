package password

import (
	"strings"
	"testing"
)

func TestHashIsNotPlaintext(t *testing.T) {
	encoded, err := NewArgon2id().Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encoded, "correct horse") {
		t.Fatal("hash contains plaintext")
	}
}

func TestVerifyCorrectAndWrong(t *testing.T) {
	h := NewArgon2id()
	encoded, err := h.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := h.Verify(encoded, "correct horse battery staple")
	if err != nil || !ok {
		t.Fatalf("correct password: ok=%v err=%v", ok, err)
	}
	ok, err = h.Verify(encoded, "wrong password")
	if err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
}

func TestHashesUseUniqueSalts(t *testing.T) {
	h := NewArgon2id()
	first, err := h.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two hashes of the same password must differ")
	}
}

func TestEncodedRecordsParameters(t *testing.T) {
	encoded, err := NewArgon2id().Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("encoded = %q", encoded)
	}
}
