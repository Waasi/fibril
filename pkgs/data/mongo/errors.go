package mongo

import "errors"

var (
	ErrNotConfigured = errors.New("set MONGO_URI and MONGO_DB in the environment or in .env")
	ErrUnreachable   = errors.New("MongoDB does not answer")
)
