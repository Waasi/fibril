package gcs

import "errors"

var (
	ErrNotConfigured = errors.New("the gcs storage isn't configured")
	errMissing       = errors.New("there is no such upload")
)
