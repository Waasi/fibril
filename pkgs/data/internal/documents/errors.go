package documents

import "github.com/waasi/fibril/pkgs/models"

func (refused refusal) Error() string {
	return refused.cause.Error()
}

func (refused refusal) Unwrap() []error {
	return []error{refused.cause, models.ErrRefused}
}
