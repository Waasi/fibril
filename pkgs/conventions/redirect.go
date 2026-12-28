package conventions

import "github.com/gofiber/fiber/v3"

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
	return ctx.Redirect().Message(noticeKey).Value
}
