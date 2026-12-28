package mail

import (
	"context"
	"io"
)

type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type Mailer interface {
	Send(ctx context.Context, message Message) error
}

type Component interface {
	Render(ctx context.Context, writer io.Writer) error
}
