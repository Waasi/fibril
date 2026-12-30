package conventions_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/models"
)

type fakeFiles map[string]models.FileAnswer

func (files fakeFiles) Answer(_ context.Context, request models.FileRequest) (models.FileAnswer, error) {
	if request.Path == "/broken" {
		return models.FileAnswer{}, errors.New("secret detail")
	}
	return files[request.Path+request.Parameters.Get("part")+string(request.Body())], nil
}

func TestServeFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(path, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := fiber.New(fiber.Config{ErrorHandler: conventions.ErrorHandler})
	server.Use(conventions.ServeFiles(fakeFiles{
		"/file":    {Status: 200, File: path, Headers: map[string]string{"Content-Type": "text/csv"}},
		"/refused": {Status: 403, Problem: "This link has expired"},
		"/moved":   {Status: 302, Location: "https://media.example.com/a"},
		"/saved7":  {Status: 204},
	}))
	server.Use(func(ctx fiber.Ctx) error { return ctx.SendString("the app") })
	app := conventionstest.New(t, server)
	app.Get("/file", conventionstest.JSON).Expect(200).Shows("content")
	app.Get("/refused", conventionstest.JSON).Expect(403).Shows("This link has expired")
	app.Get("/moved", conventionstest.JSON).Expect(302)
	app.Get("/saved?part=7", conventionstest.JSON).Expect(204)
	app.Get("/broken", conventionstest.JSON).Expect(500).Hides("secret detail")
	app.Get("/elsewhere", conventionstest.JSON).Expect(200).Shows("the app")
}
