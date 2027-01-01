package s3

import "errors"

var ErrNotConfigured = errors.New("the s3 storage isn't configured")
