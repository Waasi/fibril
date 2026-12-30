package orders

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/storage"
)

func linkToExport(ctx context.Context, store storage.Storage, key string) (string, error) {
	return store.Download(ctx, key, time.Hour)
}
