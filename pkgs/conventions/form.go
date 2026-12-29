package conventions

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func FormValue(ctx fiber.Ctx, name string) string {
	return strings.Clone(ctx.FormValue(name))
}

func ReturnPath(ctx fiber.Ctx, fallback string) string {
	path := FormValue(ctx, ReturnParameter)
	if !isLocalPath(path) {
		return fallback
	}
	return path
}

func isLocalPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, `\`) {
		return false
	}
	parsed, err := url.Parse(path)
	return err == nil && parsed.Scheme == "" && parsed.Host == "" && parsed.User == nil
}
