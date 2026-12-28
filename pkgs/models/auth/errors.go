package auth

import "errors"

var (
	ErrInvalidSession  = errors.New("invalid session")
	ErrInvalidSettings = errors.New("invalid session settings")
)
