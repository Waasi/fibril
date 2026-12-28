package records

import "errors"

var ErrNotUndone = errors.New("the replacement session is still active")
