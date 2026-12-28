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

func (refused refusedValues) Error() string {
	return errors.Join(refused.causes...).Error()
}

func (refused refusedValues) Unwrap() []error {
	return refused.causes
}
