package typestest

import (
	"context"

	"github.com/waasi/fibril/pkgs/mail/mailtest"
	"shop/types"
)

type Pinger struct {
	Err error
}

func (pinger Pinger) Ping(_ context.Context) error {
	return pinger.Err
}

func NewDeps() types.Deps {
	return types.Deps{
		Pinger: Pinger{},
		Models: NewModels(),
		Mailer: mailtest.New(),
	}
}
