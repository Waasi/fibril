package resource

import "errors"

var (
	ErrDuplicateView   = errors.New("two actions need the same view")
	ErrRouteForMany    = errors.New("--route sets the route of one action, so pass exactly one action")
	ErrUnexpectedShape = errors.New("unexpected shape")
	ErrNotFound        = errors.New("resource not found")
)
