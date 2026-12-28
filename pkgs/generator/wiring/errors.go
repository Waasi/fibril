package wiring

import "errors"

var (
	ErrConflict        = errors.New("the name is taken")
	ErrUnexpectedShape = errors.New("unexpected code")
)
