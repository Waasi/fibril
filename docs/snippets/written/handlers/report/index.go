package report

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data"

	"shop/types"
)

func index(deps types.Deps) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		company := data.ID(ctx.Query("company"))
		// #region query
		query := data.Where(data.Equal("companyId", company), data.GreaterThan("total", 100)).
			SortByDescending("createdAt").
			Page(fiber.Query(ctx, "page", 1))
		page, err := deps.Models.Invoices().Find(ctx.Context(), query)
		// #endregion query
		if err != nil {
			return err
		}
		return conventions.Render(ctx, conventions.JSON(page))
	}
}
