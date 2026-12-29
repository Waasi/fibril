package conventions

import "errors"

var (
	ErrAuthentication = errors.New("can't tell who is signed in")
	ErrPanic          = errors.New("panic")
	ErrInvalidProxies = errors.New("invalid list of trusted proxies")
	errNotObject      = errors.New("not a JSON object")
)
