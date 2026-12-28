package location

import "errors"

var ErrNoModule = errors.New("module path unavailable: run the linter inside a Go module on packages, such as ./..., not on individual files")
