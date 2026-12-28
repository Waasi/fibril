package data

import "errors"

var (
	ErrNotFound       = errors.New("not found")
	ErrInvalidDecimal = errors.New("invalid decimal")
	ErrInvalidField   = errors.New("invalid field name")
)

func (invalidID) Error() string {
	return "not a valid ID"
}

func (invalidID) Unwrap() error {
	return ErrNotFound
}
