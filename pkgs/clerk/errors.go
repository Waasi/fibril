package clerk

import "errors"

var (
	ErrInvalidWebhook = errors.New("the webhook is not signed by Clerk")
	ErrWebhooksOff    = errors.New("WebhookSecret: webhooks need the signing secret of the endpoint in Clerk's dashboard")
	ErrUnsettled      = errors.New("the user keeps changing at Clerk")

	errUnknownKey = errors.New("no key at Clerk has this ID")
)

func (invalid InvalidSetting) Error() string {
	return invalid.Name + ": " + invalid.Err.Error()
}

func (invalid InvalidSetting) Unwrap() error {
	return invalid.Err
}
