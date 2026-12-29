package auth

import "errors"

var (
	ErrInvalidToken    = errors.New("invalid reset token")
	ErrInvalidSession  = errors.New("invalid session")
	ErrInvalidSettings = errors.New("invalid session settings")
)
