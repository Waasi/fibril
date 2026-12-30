package storage

import (
	"context"
	"log"
	"time"
)

func CleanUp(ctx context.Context, store Storage, arguments []string) (bool, error) {
	settings, err := ReadSettings()
	if err != nil {
		return false, err
	}
	if len(arguments) == 0 || arguments[0] != CleanArgument {
		return false, nil
	}
	count, err := store.Clean(ctx, time.Now().Add(-settings.CleanAfter))
	log.Printf("uploads removed: %d, never saved and older than %s", count, settings.CleanAfter)
	return true, err
}
