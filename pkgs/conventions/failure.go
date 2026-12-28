package conventions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

func ErrorHandler(ctx fiber.Ctx, failure error) error {
	response := describeFailure(failure)
	if response.Status >= http.StatusInternalServerError {
		slog.Error("request failed", "method", ctx.Method(), "path", ctx.Path(), "error", failure)
	}
	ctx.Status(response.Status)
	err := Render(ctx, JSON(response), HTML(errorPage{response}), XML(response))
	if errors.Is(err, fiber.ErrNotAcceptable) {
		return ctx.JSON(response)
	}
	return err
}

func describeFailure(failure error) ErrorResponse {
	var known *fiber.Error
	if errors.As(failure, &known) {
		return ErrorResponse{Status: known.Code, Message: known.Message}
	}
	status := http.StatusInternalServerError
	return ErrorResponse{Status: status, Message: http.StatusText(status)}
}

func (page errorPage) Render(_ context.Context, writer io.Writer) error {
	return errorTemplate.Execute(writer, page.response)
}
