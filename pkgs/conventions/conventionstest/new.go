package conventionstest

import (
	"net/http/cookiejar"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func New(t testing.TB, app *fiber.App) App {
	t.Helper()
	cookies, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return App{t: t, app: app, cookies: cookies, origin: ownOrigin}
}
