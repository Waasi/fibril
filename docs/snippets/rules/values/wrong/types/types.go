package types

import "context"

type Pinger interface {
	Ping(ctx context.Context) error
}

type Settings struct {
	Currency string
}

type Deps struct {
	Pinger   Pinger
	Settings *Settings
}
