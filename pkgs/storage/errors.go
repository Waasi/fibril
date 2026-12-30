package storage

import "errors"

var (
	ErrNotUploaded = errors.New("the file isn't in storage, or its upload didn't finish")
	ErrChanged     = errors.New("the file changed after it was checked")
	ErrInvalidKey  = errors.New("invalid storage key")
	ErrSetting     = errors.New("invalid storage setting")
)
