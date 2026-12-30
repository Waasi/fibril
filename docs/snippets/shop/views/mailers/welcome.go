package mailers

import (
	"context"

	"github.com/waasi/fibril/pkgs/mail"
)

type Welcome struct {
	Name string
	Link string
}

func SendWelcome(ctx context.Context, mailer mail.Mailer, to string, data Welcome) error {
	return mail.Send(ctx, mailer, to, "Welcome", data.text(), welcomeHTML(data))
}

func (data Welcome) text() string {
	return "Hello " + data.Name + ",\n\nOpen this page to continue:\n" + data.Link + "\n"
}
