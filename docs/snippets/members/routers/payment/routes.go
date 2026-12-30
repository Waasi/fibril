package payment

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
)

func (router PaymentRouter) Register(app fiber.Router) {
	app.Use("/payments", conventions.Negotiate(fiber.MIMETextHTML, fiber.MIMEApplicationJSON), router.middlewares.Authentication.RequireUser)
	app.Get("/payments", router.handlers.Payment.ListPayments)
	app.Get("/payments/new", router.handlers.Payment.NewPayment)
	app.Post("/payments", router.handlers.Payment.CreatePayment)
	app.Get("/payments/:id", router.handlers.Payment.GetPayment)
	app.Get("/payments/:id/edit", router.handlers.Payment.EditPayment)
	app.Post("/payments/:id", router.handlers.Payment.UpdatePayment)
	app.Post("/payments/:id/delete", router.handlers.Payment.DeletePayment)
	app.Put("/payments/:id", router.handlers.Payment.UpdatePayment)
	app.Delete("/payments/:id", router.handlers.Payment.DeletePayment)
}
