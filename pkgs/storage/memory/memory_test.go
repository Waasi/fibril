package memory_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/memory"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

func TestTheMemoryStorageBehavesLikeAnyStorage(t *testing.T) {
	storagetest.Run(t, func(*testing.T) (storage.Storage, *http.Client) {
		store := memory.New()
		return store, store.Client()
	})
}

func TestLinksExpire(t *testing.T) {
	store := memory.New()
	link, err := store.Upload(t.Context(), storage.Upload{Key: storage.NewUploadKey(4), Type: "text/plain", Lifetime: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := storagetest.Send(t.Context(), store.Client(), link, []byte("text")); !errors.Is(err, storagetest.ErrRefused) {
		t.Errorf("an expired link: %v", err)
	}
}
