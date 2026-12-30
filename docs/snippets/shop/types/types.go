package types

import (
	"context"
	"github.com/waasi/fibril/pkgs/mail"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Pinger Pinger
	Models Models

	Mailer mail.Mailer
}
