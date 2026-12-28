package ses

import (
	"context"
	"fmt"
	netmail "net/mail"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"

	"github.com/waasi/fibril/pkgs/mail"
)

func (mailer Mailer) Send(ctx context.Context, message mail.Message) error {
	if err := message.Check(); err != nil {
		return err
	}
	recipient, err := netmail.ParseAddress(message.To)
	if err != nil {
		return err
	}
	body := types.Body{Text: contentOf(message.Text)}
	if message.HTML != "" {
		body.Html = contentOf(message.HTML)
	}
	_, err = mailer.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(mailer.from),
		Destination:      &types.Destination{ToAddresses: []string{recipient.String()}},
		Content:          &types.EmailContent{Simple: &types.Message{Subject: contentOf(message.Subject), Body: &body}},
	})
	if err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	return nil
}

func contentOf(text string) *types.Content {
	return &types.Content{Data: aws.String(text), Charset: aws.String(charset)}
}
