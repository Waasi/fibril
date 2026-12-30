package storagetest

import (
	"net/http"
	"testing"

	"github.com/waasi/fibril/pkgs/storage"
)

type Open func(t *testing.T) (storage.Storage, *http.Client)

type transport struct {
	links storage.Links
}
