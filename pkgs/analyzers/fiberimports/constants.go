package fiberimports

const (
	fiberPath         = "github.com/gofiber/fiber"
	conventionsModule = "github.com/waasi/fibril"

	message = "Only handlers/, middlewares/, routers/ and cmd/ may import Fiber. " +
		"Read what you need from fiber.Ctx in the handler and pass plain values to business logic."
)
