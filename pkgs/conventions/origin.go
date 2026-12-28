package conventions

import (
	"net/http"
	"net/url"

	"github.com/gofiber/fiber/v3"
)

func SameOrigin() fiber.Handler {
	protection := http.NewCrossOriginProtection()
	return func(ctx fiber.Ctx) error {
		request := http.Request{
			Method: ctx.Method(),
			Host:   string(ctx.Request().Host()),
			Header: http.Header{},
			URL:    &url.URL{Path: ctx.Path()},
		}
		for _, name := range []string{"Origin", "Sec-Fetch-Site"} {
			if value := ctx.Get(name); value != "" {
				request.Header.Set(name, value)
			}
		}
		if err := protection.Check(&request); err != nil {
			return fiber.NewError(fiber.StatusForbidden, "This request came from another site")
		}
		return ctx.Next()
	}
}
