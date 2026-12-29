package conventions

import "github.com/gofiber/fiber/v3"

func Public(ctx fiber.Ctx) error {
	return ctx.Next()
}
