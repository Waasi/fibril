package receipt

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data"

	"shop/pkgs/models/users"
	"shop/types"
	"shop/views/mailers"
)

func send(deps types.Deps) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		user, isSignedIn := conventions.CurrentUser[users.User](ctx)
		if !isSignedIn {
			return fiber.ErrUnauthorized
		}
		invoice, err := deps.Models.Invoices().FindByID(ctx.Context(), data.ID(ctx.Params("id")))
		if err != nil {
			return err
		}
		link := ctx.BaseURL() + "/invoices/" + invoice.ID.String()
		if err := mailers.SendReceipt(ctx.Context(), deps.Mailer, user.Email, mailers.Receipt{Name: user.Email, Link: link}); err != nil {
			return err
		}
		return conventions.Render(ctx, conventions.NoContent())
	}
}
