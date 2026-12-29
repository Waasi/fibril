package conventions_test

import (
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
)

func TestPublicLetsEveryoneThroughAndIsListed(t *testing.T) {
	app := newApp(t, func(app *fiber.App) { app.Get("/", conventions.Public, showNothing) })
	app.Send("GET", "/", "*/*").Expect(200)
	listed := fiber.New()
	listed.Get("/", conventions.Public, showNothing)
	if routes := conventions.Routes(listed); len(routes) != 1 || len(routes[0].Middlewares) != 1 || routes[0].Middlewares[0] != "conventions.Public" {
		t.Errorf("listed as %+v", routes)
	}
}
