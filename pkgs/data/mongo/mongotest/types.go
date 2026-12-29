package mongotest

import "sync/atomic"

type patience struct {
	isGone atomic.Bool
}
