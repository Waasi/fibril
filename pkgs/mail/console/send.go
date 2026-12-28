package console

import (
	"context"
	"fmt"
	"strings"

	"github.com/waasi/fibril/pkgs/mail"
)

func (mailer Mailer) Send(ctx context.Context, message mail.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := message.Check(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(mailer.output, "\n--- Email, printed and not sent ---\nTo: %s\nSubject: %s\n\n%s\n---\n\n", message.To, message.Subject, strings.TrimSpace(message.Text))
	return err
}
