package password

import "github.com/hyousaa/peopleos-be/internal/platform/password"

type Argon2id struct{}

func NewArgon2id() *Argon2id {
	return &Argon2id{}
}

func (a *Argon2id) Hash(plain string) (string, error) {
	return password.Hash(plain)
}

func (a *Argon2id) Verify(encoded, plain string) (bool, error) {
	return password.Verify(encoded, plain)
}
