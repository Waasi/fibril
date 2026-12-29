package conventions

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

func LimitRequests(most int, window time.Duration, keyOf func(ctx fiber.Ctx) string) fiber.Handler {
	if most < 1 || window < shortestWindow {
		panic(fmt.Sprintf("can't limit requests to %d every %v: allow at least one a second", most, window))
	}
	return limiter.New(limiter.Config{
		Max:        most,
		Expiration: window,
		KeyGenerator: func(ctx fiber.Ctx) string {
			digest := sha256.Sum256([]byte(keyOf(ctx)))
			return hex.EncodeToString(digest[:])
		},
		LimitReached: func(fiber.Ctx) error { return fiber.ErrTooManyRequests },
	})
}
