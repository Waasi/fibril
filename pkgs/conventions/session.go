package conventions

import (
	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models/auth"
)

func SetSessionCookie(ctx fiber.Ctx, cookie auth.Cookie) {
	expiresAt := cookie.ExpiresAt
	if cookie.Value == "" {
		expiresAt = longAgo
	}
	ctx.Cookie(&fiber.Cookie{
		Name:     auth.SessionCookie,
		Value:    cookie.Value,
		Path:     "/",
		Expires:  expiresAt,
		Secure:   cookie.IsSecure,
		HTTPOnly: true,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
	ctx.Set(fiber.HeaderCacheControl, "no-store")
}
