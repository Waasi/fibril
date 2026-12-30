package conventions

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models"
)

func ServeFiles(server FileServer) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		parameters := url.Values{}
		for name, value := range ctx.Queries() {
			parameters.Set(strings.Clone(name), strings.Clone(value))
		}
		answer, err := server.Answer(ctx.Context(), models.FileRequest{
			Method: ctx.Method(), Path: ctx.Path(), Parameters: parameters, ContentType: ctx.Get(fiber.HeaderContentType), Body: ctx.Body,
		})
		switch {
		case err != nil:
			return err
		case answer.Status == 0:
			return ctx.Next()
		case answer.Problem != "":
			return fiber.NewError(answer.Status, answer.Problem)
		case answer.File != "":
			if err := ctx.SendFile(answer.File, fiber.SendFile{ByteRange: true, CacheDuration: -1}); err != nil {
				return err
			}
		case answer.Location != "":
			ctx.Set(fiber.HeaderLocation, answer.Location)
			ctx.Status(answer.Status)
		default:
			ctx.Status(answer.Status)
		}
		for name, value := range answer.Headers {
			ctx.Set(name, value)
		}
		return nil
	}
}
