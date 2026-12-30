package invoice

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data"

	"shop/types"
	views "shop/views/invoice"
)

func listInvoices(deps types.Deps) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		query := data.Query{}.SortByDescending("createdAt").Page(fiber.Query(ctx, "page", 1))
		page, err := deps.Models.Invoices().Find(ctx.Context(), query)
		if err != nil {
			return err
		}
		names, err := findNames(ctx.Context(), deps, page.Items...)
		if err != nil {
			return err
		}
		content := views.IndexData{Page: page, Names: names}
		return conventions.Render(ctx,
			conventions.HTML(views.IndexHTML(content)),
			conventions.JSON(views.IndexJSON(content)),
		)
	}
}
