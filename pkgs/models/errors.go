package models

import "errors"

var (
	ErrNotFound        = errors.New("not found")
	ErrDuplicate       = errors.New("already exists")
	ErrRefused         = errors.New("not saved")
	ErrInvalidName     = errors.New("invalid name")
	ErrUnknownFormat   = errors.New("unknown format")
	ErrInvalidRoute    = errors.New("invalid route")
	ErrUnknownDatabase = errors.New("unknown database")
)
