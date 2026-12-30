package pricing

import "github.com/gofiber/fiber/v3"

func Total(ctx fiber.Ctx, price int) int {
	return price * fiber.Query(ctx, "quantity", 1)
}
