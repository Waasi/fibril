package records

import "errors"

var (
	ErrNoHash     = errors.New("a password needs a hash")
	ErrBrokenSeal = errors.New("the replacement of a refresh token can't be read")
	ErrNotUndone  = errors.New("the replacement session is still active")
)
