package conventions

import (
	"context"
	"encoding/xml"
	"io"
	"net/netip"
	"sync"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models"
)

type Component interface {
	Render(ctx context.Context, writer io.Writer) error
}

type Format struct {
	mediaTypes []string
	write      func(ctx fiber.Ctx) error
}

type Proxies struct {
	trusted []netip.Prefix
}

type tracker struct {
	mutex   sync.Mutex
	running int
	idle    chan struct{}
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

type FileServer interface {
	Answer(ctx context.Context, request models.FileRequest) (models.FileAnswer, error)
}
