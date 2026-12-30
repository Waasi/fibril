package orders

import "github.com/gofiber/fiber/v3"

func (router OrdersRouter) Register(app fiber.Router) {
	app.Get("/orders", router.handlers.Orders.Index)
	app.Get("/orders/:id", router.handlers.Orders.Show)
}
