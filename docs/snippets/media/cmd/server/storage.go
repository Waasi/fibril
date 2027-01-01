package main

import (
	"context"
	"log"
	"os"

	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/disk"
)

func newStorage() storage.Storage {
	store, err := openStorage()
	if err != nil {
		log.Fatal(err)
	}
	isCleaning, err := storage.CleanUp(context.Background(), store, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if isCleaning {
		os.Exit(0)
	}
	return store
}

func openStorage() (storage.Storage, error) {
	switch adapter := os.Getenv("STORAGE"); adapter {
	case "":
		log.Fatal("STORAGE is not set: use STORAGE=disk to keep files in the folder storage of this project")
	case "disk":
		return disk.New("storage")
	default:
		log.Fatalf("STORAGE is %q, which openStorage in cmd/server/storage.go doesn't know", adapter)
	}
	return nil, nil
}
