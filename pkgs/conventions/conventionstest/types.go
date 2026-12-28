package conventionstest

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type App struct {
	t       testing.TB
	app     *fiber.App
	cookies http.CookieJar
	origin  string

	authorization string
}

type Response struct {
	Status int
	Header http.Header
	Body   string

	t      testing.TB
	name   string
	accept string
}

type request struct {
	method      string
	path        string
	accept      string
	contentType string
	body        string
}
