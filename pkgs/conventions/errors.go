package conventions

import "errors"

var (
	ErrAuthentication = errors.New("can't tell who is signed in")
	ErrPanic          = errors.New("panic")
)
