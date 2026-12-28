package conventions

import (
	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions/notices"
)

func Flash() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		if notice := ctx.Redirect().Message(noticeKey).Value; notice != "" {
			ctx.SetContext(notices.With(ctx.Context(), notice))
		}
		return ctx.Next()
	}
}
