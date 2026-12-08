package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePasswordRejectsShortAndWeak(t *testing.T) {
	if err := ValidatePassword("long-enough-passphrase"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
	if !errors.Is(ValidatePassword("short"), ErrWeakPassword) {
		t.Fatal("short password must be weak")
	}
	if !errors.Is(ValidatePassword("passwordpassword"), ErrWeakPassword) {
		t.Fatal("weak-list password must be weak")
	}
	if !errors.Is(ValidatePassword(strings.Repeat("a", 129)), ErrWeakPassword) {
		t.Fatal("password over 128 characters must be weak")
	}
}
