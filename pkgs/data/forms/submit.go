package forms

import (
	"context"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models"
)

func Submit[T any, PT data.Model[T]](ctx context.Context, submission Submission[T]) error {
	document, state, err := Parse[T, PT](submission.ContentType, submission.Body, submission.Document)
	if err != nil {
		return models.BadRequest{Cause: err}
	}
	if !state.IsValid() {
		return submission.Invalid(document, state)
	}
	saved, err := submission.Save(ctx, document)
	if problems, ok := data.FieldErrorsOf(err); ok {
		return submission.Invalid(document, state.WithErrors(problems))
	}
	if err != nil {
		return err
	}
	return submission.Saved(saved)
}
