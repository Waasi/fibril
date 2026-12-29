package conventions

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func FormValue(ctx fiber.Ctx, name string) string {
	if ctx.Method() == http.MethodGet || ctx.Method() == http.MethodHead {
		return strings.Clone(ctx.Query(name))
	}
	switch bodyType(ctx) {
	case fiber.MIMEApplicationJSON:
		return jsonValue(ctx.Body(), name)
	case fiber.MIMEMultipartForm:
		form, err := ctx.MultipartForm()
		if err != nil || len(form.Value[name]) == 0 {
			return ""
		}
		return strings.Clone(form.Value[name][0])
	}
	return string(ctx.Request().PostArgs().Peek(name))
}

func CheckBody() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		if len(ctx.Body()) == 0 {
			return ctx.Next()
		}
		switch bodyType(ctx) {
		case fiber.MIMEApplicationForm, fiber.MIMEMultipartForm:
			return ctx.Next()
		case fiber.MIMEApplicationJSON:
			if _, err := readObject(ctx.Body()); err != nil {
				return fiber.NewError(fiber.StatusBadRequest, "The body must be a JSON object")
			}
			return ctx.Next()
		}
		return fiber.NewError(fiber.StatusUnsupportedMediaType, "Send a form or JSON")
	}
}

func bodyType(ctx fiber.Ctx) string {
	mediaType, _, err := mime.ParseMediaType(ctx.Get(fiber.HeaderContentType))
	if err != nil {
		return ""
	}
	return mediaType
}

func jsonValue(body []byte, name string) string {
	fields, err := readObject(body)
	if err != nil {
		return ""
	}
	var value string
	if err := json.Unmarshal(fields[name], &value); err != nil {
		return ""
	}
	return value
}

func readObject(body []byte) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errNotObject
	}
	return fields, nil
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
