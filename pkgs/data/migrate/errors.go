package migrate

import "errors"

var (
	ErrIrreversible = errors.New("this migration has no Down, so it can't be rolled back")
	ErrMissingCode  = errors.New("this migration was applied but its file is gone")
	ErrInvalid      = errors.New("invalid migration")
	ErrUsage        = errors.New("usage: migrate up | down [steps] | status")
)
