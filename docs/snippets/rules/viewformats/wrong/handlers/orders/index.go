package orders

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"

	"demo/types"
	views "demo/views/orders"
)

func index(_ types.Deps) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		data := views.IndexData{Title: "Index"}
		return conventions.Render(ctx,
			conventions.HTML(views.IndexHTML(data)),
			conventions.JSON(map[string]string{"title": data.Title}),
		)
	}
}
