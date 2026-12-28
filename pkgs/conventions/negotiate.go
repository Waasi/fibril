package conventions

import "github.com/gofiber/fiber/v3"

func Negotiate(mediaTypes ...string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		ctx.Vary(fiber.HeaderAccept)
		accepted := ctx.Accepts(mediaTypes...)
		if accepted == "" {
			return fiber.ErrNotAcceptable
		}
		fiber.Locals(ctx, negotiatedKey{}, accepted)
		return ctx.Next()
	}
}

func Negotiated(ctx fiber.Ctx) string {
	return fiber.Locals[string](ctx, negotiatedKey{})
}
