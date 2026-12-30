package types

import "context"

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Pinger Pinger
}
