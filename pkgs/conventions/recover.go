package conventions

import (
	"fmt"
	"runtime/debug"

	"github.com/gofiber/fiber/v3"
)

func Recover() fiber.Handler {
	return func(ctx fiber.Ctx) (failure error) {
		defer func() {
			if cause := recover(); cause != nil {
				failure = fmt.Errorf("%w: %v\n%s", ErrPanic, cause, debug.Stack())
			}
		}()
		return ctx.Next()
	}
}
