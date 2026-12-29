package records

import "errors"

var (
	ErrNoHash    = errors.New("a password needs a hash")
	ErrNotUndone = errors.New("the replacement session is still active")
)
