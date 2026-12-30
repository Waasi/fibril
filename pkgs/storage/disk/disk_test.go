package disk_test

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/disk"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

func openIn(t *testing.T, folder string) (*disk.Storage, *http.Client) {
	t.Helper()
	store, err := disk.New(folder)
	if err != nil {
		t.Fatal(err)
	}
	return store, storagetest.Client(storage.NewLinks(store))
}

func upload(t *testing.T, store storage.Storage, lifetime time.Duration) storage.Link {
	t.Helper()
	link, err := store.Upload(t.Context(), storage.Upload{Key: storage.NewUploadKey(4), Type: "text/plain", Lifetime: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func TestTheDiskBehavesLikeAnyStorage(t *testing.T) {
	storagetest.Run(t, func(t *testing.T) (storage.Storage, *http.Client) { return openIn(t, t.TempDir()) })
}

func TestLinksExpire(t *testing.T) {
	store, client := openIn(t, t.TempDir())
	if err := storagetest.Send(t.Context(), client, upload(t, store, -time.Minute), []byte("text")); !errors.Is(err, storagetest.ErrRefused) {
		t.Errorf("an expired link: %v", err)
	}
}

func TestLinksCannotBeChanged(t *testing.T) {
	store, client := openIn(t, t.TempDir())
	link := upload(t, store, time.Hour)
	for name, change := range map[string][2]string{
		"longer life": {"expires=", "expires=9"}, "other place": {"offset=0", "offset=9"}, "no signature": {"signature=", "nothing="},
	} {
		part := link.Parts[0]
		part.URL = strings.Replace(part.URL, change[0], change[1], 1)
		if err := storagetest.SendPart(t.Context(), client, part, []byte("text")); !errors.Is(err, storagetest.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	address, err := store.Download(t.Context(), link.Key, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	reading := link.Parts[0]
	reading.URL = address
	if err := storagetest.SendPart(t.Context(), client, reading, []byte("text")); !errors.Is(err, storagetest.ErrRefused) {
		t.Errorf("uploading with a link to download: %v", err)
	}
}

func TestLinksAndUploadsSurviveARestart(t *testing.T) {
	folder := t.TempDir()
	before, _ := openIn(t, folder)
	link := upload(t, before, time.Hour)
	after, client := openIn(t, folder)
	if err := storagetest.Send(t.Context(), client, link, []byte("text")); err != nil {
		t.Fatal(err)
	}
	if stored, err := after.Check(t.Context(), link.Key); err != nil || string(stored.Start) != "text" {
		t.Errorf("got %q, %v", stored.Start, err)
	}
}

func TestSentFilesCannotRunScripts(t *testing.T) {
	store, client := openIn(t, t.TempDir())
	link := upload(t, store, time.Hour)
	if err := storagetest.Send(t.Context(), client, link, []byte("text")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Check(t.Context(), link.Key); err != nil {
		t.Fatal(err)
	}
	address, err := store.Download(t.Context(), link.Key, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Head("http://localhost" + address)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(response.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("answered %d with %v", response.StatusCode, response.Header)
	}
}

func TestTheFolderIsOnlyForTheOwner(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "storage")
	openIn(t, folder)
	for path, want := range map[string]os.FileMode{folder: 0o700, filepath.Join(folder, "signing.key"): 0o600} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != want {
			t.Errorf("%s has mode %v, %v", path, info.Mode(), err)
		}
	}
	if err := os.WriteFile(filepath.Join(folder, "signing.key"), []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := disk.New(folder); err == nil {
		t.Error("a key that is too short was accepted")
	}
}

func TestFoldersThatCannotBeWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := disk.New(file); err == nil {
		t.Error("a file was accepted as the folder")
	}
}

func TestOtherAddressesAreNotServed(t *testing.T) {
	store, _ := openIn(t, t.TempDir())
	for _, path := range []string{"/", "/storage/", "/storage/signing.key", "/storage/" + storage.NewKey(false), "/storage/files/../signing.key", "/files/a"} {
		answer, err := storage.NewLinks(store).Answer(t.Context(), models.FileRequest{Method: "GET", Path: path, Parameters: url.Values{}})
		if err != nil || answer.Status != 0 {
			t.Errorf("%s: %+v, %v", path, answer, err)
		}
	}
}
