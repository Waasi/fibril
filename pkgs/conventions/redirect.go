package conventions

import (
	"cmp"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions/notices"
)

func Redirect(path, notice string) Format {
	return Format{
		mediaTypes: []string{fiber.MIMETextHTML},
		write: func(ctx fiber.Ctx) error {
			return ctx.Redirect().With(noticeKey, notice).To(path)
		},
	}
}

func NoContent() Format {
	return Format{
		mediaTypes: []string{fiber.MIMEApplicationJSON},
		write:      func(ctx fiber.Ctx) error { return ctx.SendStatus(fiber.StatusNoContent) },
	}
}

func Notice(ctx fiber.Ctx) string {
	return cmp.Or(notices.Of(ctx.Context()), ctx.Redirect().Message(noticeKey).Value)
}
