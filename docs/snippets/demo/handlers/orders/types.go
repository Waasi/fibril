package orders

import "github.com/gofiber/fiber/v3"

type OrdersHandler struct {
	Index fiber.Handler
	Show  fiber.Handler
}
