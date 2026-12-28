package conventions

import (
	"bytes"
	"slices"

	"github.com/gofiber/fiber/v3"
)

func CheckAccept(ctx fiber.Ctx, mediaTypes ...string) error {
	if ctx.Accepts(mediaTypes...) == "" {
		return fiber.ErrNotAcceptable
	}
	return nil
}

func Render(ctx fiber.Ctx, formats ...Format) error {
	ctx.Vary(fiber.HeaderAccept)
	var offers []string
	for _, format := range formats {
		offers = append(offers, format.mediaTypes...)
	}
	accepted := Negotiated(ctx)
	if !slices.Contains(offers, accepted) {
		accepted = ctx.Accepts(offers...)
	}
	for _, format := range formats {
		if slices.Contains(format.mediaTypes, accepted) {
			return format.write(ctx)
		}
	}
	return fiber.ErrNotAcceptable
}

func HTML(component Component) Format {
	return Format{
		mediaTypes: []string{fiber.MIMETextHTML},
		write: func(ctx fiber.Ctx) error {
			var page bytes.Buffer
			if err := component.Render(ctx.Context(), &page); err != nil {
				return err
			}
			ctx.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
			return ctx.Send(page.Bytes())
		},
	}
}

func JSON(response any) Format {
	return Format{
		mediaTypes: []string{fiber.MIMEApplicationJSON},
		write:      func(ctx fiber.Ctx) error { return ctx.JSON(response) },
	}
}

func XML(response any) Format {
	return Format{
		mediaTypes: []string{fiber.MIMEApplicationXML, fiber.MIMETextXML},
		write:      func(ctx fiber.Ctx) error { return ctx.XML(response) },
	}
}
