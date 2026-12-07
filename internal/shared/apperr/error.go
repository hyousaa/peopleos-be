package apperr

type Error struct {
	Status  int
	Code    string
	Message string
	Field   string
}

func (e Error) Error() string {
	return e.Message
}
