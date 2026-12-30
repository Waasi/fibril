package storage

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/waasi/fibril/pkgs/models"
)

func (links Links) Answer(ctx context.Context, request models.FileRequest) (models.FileAnswer, error) {
	key, isStorage := strings.CutPrefix(request.Path, Path)
	if !isStorage || links.storage == nil || CheckKey(key) != nil {
		return models.FileAnswer{}, nil
	}
	if server, isServer := links.storage.(Server); isServer && request.Parameters.Has(signatureParameter) {
		return server.Serve(key, request)
	}
	if !IsPublic(key) || request.Method != http.MethodGet && request.Method != http.MethodHead {
		return models.FileAnswer{}, nil
	}
	address := links.settings.PublicLink(key)
	if links.settings.PublicURL == "" {
		signed, err := links.storage.Download(ctx, key, links.settings.ViewLifetime)
		if err != nil {
			return models.FileAnswer{}, err
		}
		address = signed
	}
	maxAge := min(publicRedirectMaxAge, links.settings.ViewLifetime/2)
	return models.FileAnswer{
		Status: http.StatusFound, Location: address,
		Headers: map[string]string{"Cache-Control": fmt.Sprintf("public, max-age=%d", int(maxAge.Seconds()))},
	}, nil
}
