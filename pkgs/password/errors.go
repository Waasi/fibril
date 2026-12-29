package password

import "errors"

var (
	ErrInvalidSettings = errors.New("invalid password sign-in settings")
	ErrInvalidHash     = errors.New("not an argon2id hash")
)
