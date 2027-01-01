package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/disk"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

type fiberTransport struct {
	app *fiber.App
}

func (transport fiberTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport.app.Test(request, fiber.TestConfig{Timeout: time.Minute})
}

func newFileApp(t *testing.T) (storage.Storage, *fiber.App) {
	t.Helper()
	store, err := disk.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: conventions.ErrorHandler})
	app.Use(conventions.ServeFiles(storage.NewLinks(store)))
	app.Use(func(ctx fiber.Ctx) error { return ctx.SendString("the app") })
	return store, app
}

func TestFiberServesTheFilesOfTheDisk(t *testing.T) {
	storagetest.Run(t, func(t *testing.T) (storage.Storage, *http.Client) {
		store, app := newFileApp(t)
		return store, &http.Client{Transport: fiberTransport{app}}
	})
}

func TestFiberServesOnlyStorageAddresses(t *testing.T) {
	_, app := newFileApp(t)
	for path, want := range map[string]string{
		"/": "the app", "/storage/signing.key?signature=x": "the app", "/storage/" + storage.NewKey(false): "the app",
		"/storage/files/../signing.key?signature=x": "the app",
	} {
		response, err := app.Test(httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(response.Body)
		if err = errors.Join(err, response.Body.Close()); err != nil || string(content) != want {
			t.Errorf("%s: %q, %v", path, content, err)
		}
	}
	response, err := app.Test(httptest.NewRequestWithContext(t.Context(), "GET", "/storage/"+storage.NewKey(true), nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusFound || response.Header.Get("Location") == "" || response.Header.Get("Cache-Control") == "" {
		t.Errorf("a public file: %d, %v", response.StatusCode, response.Header)
	}
}

func TestSampleFilesHaveAValidKey(t *testing.T) {
	if err := storage.CheckKept(datatest.File("sample.jpg", "image/jpeg").Key); err != nil {
		t.Error(err)
	}
}
