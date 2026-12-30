package orders

import "github.com/gofiber/fiber/v3"

func LinkTo(ctx fiber.Ctx) string {
	return ctx.BaseURL() + "/orders/" + ctx.Params("id")
}
