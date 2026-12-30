package orders

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
)

func (router OrdersRouter) Register(app fiber.Router) {
	app.Use("/orders", conventions.Negotiate(fiber.MIMETextHTML, fiber.MIMEApplicationJSON), conventions.Public)
	app.Get("/orders", router.handlers.Orders.Index)
	app.Get("/orders/:id", router.handlers.Orders.Show)
}
