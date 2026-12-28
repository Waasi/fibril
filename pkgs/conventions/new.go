package conventions

import (
	"log/slog"

	"github.com/gofiber/fiber/v3"
)

func NewErrorHandler(formats func(ErrorResponse) []Format) fiber.ErrorHandler {
	return func(ctx fiber.Ctx, failure error) error {
		err := answerFailure(ctx, failure, formats)
		if err != nil {
			slog.Error("the error page failed", "path", ctx.Path(), "error", err)
			return answerFailure(ctx, failure, plainFormats)
		}
		return nil
	}
}
