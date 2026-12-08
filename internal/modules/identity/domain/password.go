package domain

import (
	"errors"
	"strings"
)

var ErrWeakPassword = errors.New("weak password")

const (
	minPasswordLength = 12
	maxPasswordLength = 128
)

var weakPasswords = map[string]struct{}{
	"passwordpassword": {},
	"123456789012":     {},
	"qwertyqwerty12":   {},
	"letmein123456":    {},
	"adminadmin123":    {},
	"welcome123456":    {},
	"iloveyou12345":    {},
	"abcabcabcabc":     {},
	"111111111111":     {},
	"123123123123":     {},
	"passpasspass1":    {},
	"password12345":    {},
	"qwertyuiop123":    {},
	"asdfghjkl123":     {},
	"zaq12wsxcd12":     {},
	"monkey123456":     {},
	"dragon123456":     {},
	"sunshine12345":    {},
	"princess12345":    {},
	"football12345":    {},
}

func ValidatePassword(password string) error {
	if len(password) < minPasswordLength || len(password) > maxPasswordLength {
		return ErrWeakPassword
	}
	if _, weak := weakPasswords[strings.ToLower(password)]; weak {
		return ErrWeakPassword
	}
	return nil
}
