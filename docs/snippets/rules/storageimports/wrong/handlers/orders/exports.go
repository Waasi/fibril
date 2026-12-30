package orders

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/storage/disk"
)

func linkToExport(ctx context.Context, key string) (string, error) {
	store, err := disk.New("storage")
	if err != nil {
		return "", err
	}
	return store.Download(ctx, key, time.Hour)
}
