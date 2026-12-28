package models

import "errors"

var (
	ErrNotFound        = errors.New("not found")
	ErrInvalidName     = errors.New("invalid name")
	ErrUnknownFormat   = errors.New("unknown format")
	ErrInvalidRoute    = errors.New("invalid route")
	ErrUnknownDatabase = errors.New("unknown database")
)
