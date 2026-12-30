package invoice

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data/forms"

	"shop/pkgs/models/invoices"
	"shop/types"
	views "shop/views/invoice"
)

func createInvoice(deps types.Deps) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		return forms.Submit(ctx.Context(), forms.Submission[invoices.Invoice]{
			ContentType: ctx.Get(fiber.HeaderContentType),
			Body:        ctx.Body(),
			Save:        deps.Models.Invoices().Create,
			Invalid:     renderInvalid(ctx, deps),
			Saved: func(created invoices.Invoice) error {
				return conventions.Render(ctx.Status(fiber.StatusCreated),
					conventions.Redirect("/invoices/"+created.ID.String(), "Invoice created."),
					conventions.JSON(views.ShowJSON(views.ShowData{Document: created})),
				)
			},
		})
	}
}
