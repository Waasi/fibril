package conventions

import (
	"context"
	"encoding/xml"
	"io"

	"github.com/gofiber/fiber/v3"
)

type Component interface {
	Render(ctx context.Context, writer io.Writer) error
}

type Format struct {
	mediaTypes []string
	write      func(ctx fiber.Ctx) error
}

type negotiatedKey struct{}

type userKey struct{}

type sessionKey struct{}

type ErrorResponse struct {
	XMLName xml.Name `json:"-" xml:"error"`
	Status  int      `json:"status" xml:"status"`
	Message string   `json:"message" xml:"message"`
}

type errorPage struct {
	response ErrorResponse
}
