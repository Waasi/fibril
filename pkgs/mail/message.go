package mail

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"unicode"
)

func Send(ctx context.Context, mailer Mailer, to, subject, text string, html Component) error {
	message := Message{To: to, Subject: subject, Text: text}
	if html != nil {
		var page strings.Builder
		if err := html.Render(ctx, &page); err != nil {
			return err
		}
		message.HTML = page.String()
	}
	return mailer.Send(ctx, message)
}

func (message Message) Check() error {
	if _, err := mail.ParseAddress(message.To); err != nil || hasControl(message.To) {
		return fmt.Errorf("%w: the recipient must be one address", ErrInvalidMessage)
	}
	if strings.TrimSpace(message.Subject) == "" || hasControl(message.Subject) {
		return fmt.Errorf("%w: the subject must be one line of text", ErrInvalidMessage)
	}
	if strings.TrimSpace(message.Text) == "" {
		return fmt.Errorf("%w: it needs a plain text body", ErrInvalidMessage)
	}
	return nil
}

func hasControl(text string) bool {
	return strings.ContainsFunc(text, unicode.IsControl)
}
