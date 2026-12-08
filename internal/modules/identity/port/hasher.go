package port

type Hasher interface {
	Hash(password string) (string, error)
	Verify(encoded, password string) (bool, error)
}
