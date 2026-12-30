package status

import "github.com/gofiber/fiber/v3"

func Register(app fiber.Router) {
	app.Get("/status", func(ctx fiber.Ctx) error { return ctx.SendString("ok") })
}
