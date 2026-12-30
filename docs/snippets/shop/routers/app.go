package routers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"

	"shop/handlers"
	"shop/middlewares"
	"shop/types"
	"shop/views/errorpages"
)

func NewApp(deps types.Deps) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: conventions.NewErrorHandler(errorFormats)})
	shared := middlewares.New(deps)
	app.Use(conventions.Recover(), conventions.Flash(), shared.CrossOrigin.Protect)
	New(handlers.New(deps), shared).Register(app)
	return app
}

func errorFormats(problem conventions.ErrorResponse) []conventions.Format {
	data := errorpages.ShowData{Status: problem.Status, Message: problem.Message}
	return []conventions.Format{
		conventions.HTML(errorpages.ShowHTML(data)),
		conventions.JSON(errorpages.ShowJSON(data)),
	}
}
