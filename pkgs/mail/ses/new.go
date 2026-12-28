package ses

import (
	"context"
	"fmt"
	"net/mail"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

func New(ctx context.Context, from string) (Mailer, error) {
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return Mailer{}, fmt.Errorf("%w: %q is not a sender address, such as Shop <shop@example.com>", ErrNotConfigured, from)
	}
	settings, err := config.LoadDefaultConfig(ctx, config.WithHTTPClient(awshttp.NewBuildableClient().WithTimeout(timeout)))
	if err != nil {
		return Mailer{}, fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	if settings.Region == "" {
		return Mailer{}, fmt.Errorf("%w: set AWS_REGION to the region of your SES account", ErrNotConfigured)
	}
	return Mailer{sesv2.NewFromConfig(settings), sender.String()}, nil
}
