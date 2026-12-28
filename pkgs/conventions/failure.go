package conventions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models"
)

func ErrorHandler(ctx fiber.Ctx, failure error) error {
	return answerFailure(ctx, failure, plainFormats)
}

func answerFailure(ctx fiber.Ctx, failure error, formats func(ErrorResponse) []Format) error {
	response := describeFailure(failure)
	if response.Status >= http.StatusInternalServerError {
		slog.Error("request failed", "method", ctx.Method(), "path", ctx.Path(), "error", failure)
	}
	ctx.Status(response.Status)
	offered := formats(response)
	err := Render(ctx, offered...)
	if errors.Is(err, fiber.ErrNotAcceptable) && len(offered) > 0 {
		return offered[0].write(ctx)
	}
	return err
}

func describeFailure(failure error) ErrorResponse {
	var known *fiber.Error
	var refused models.BadRequest
	switch {
	case errors.As(failure, &known) && known.Code != http.StatusInternalServerError:
		return ErrorResponse{Status: known.Code, Message: known.Message}
	case errors.As(failure, &refused):
		return ErrorResponse{Status: http.StatusBadRequest, Message: refused.Error()}
	case errors.Is(failure, models.ErrNotFound):
		return describeStatus(http.StatusNotFound)
	}
	return describeStatus(http.StatusInternalServerError)
}

func describeStatus(status int) ErrorResponse {
	return ErrorResponse{Status: status, Message: http.StatusText(status)}
}

func plainFormats(response ErrorResponse) []Format {
	return []Format{JSON(response), HTML(errorPage{response}), XML(response)}
}

func (page errorPage) Render(_ context.Context, writer io.Writer) error {
	return errorTemplate.Execute(writer, page.response)
}
