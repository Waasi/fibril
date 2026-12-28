package conventions_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/conventions/notices"
	"github.com/waasi/fibril/pkgs/models"
)

type view func(ctx context.Context) string

func (view view) Render(ctx context.Context, writer io.Writer) error {
	content := view(ctx)
	if content == "" {
		return errors.New("secret detail")
	}
	_, err := io.WriteString(writer, content)
	return err
}

func pageOf(format string, values ...any) conventions.Format {
	return conventions.HTML(view(func(ctx context.Context) string {
		return "<p>" + notices.Of(ctx) + "</p>" + fmt.Sprintf(format, values...)
	}))
}

func errorFormats(problem conventions.ErrorResponse) []conventions.Format {
	return []conventions.Format{pageOf("<h1>Problem %d</h1>", problem.Status), conventions.JSON(problem)}
}

func newApp(t *testing.T, register func(app *fiber.App)) conventionstest.App {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: conventions.NewErrorHandler(errorFormats)})
	app.Use(conventions.Recover(), conventions.Flash(), conventions.SameOrigin())
	register(app)
	return conventionstest.New(t, app)
}

func TestNegotiateChoosesTheFormatOnce(t *testing.T) {
	changes := 0
	app := newApp(t, func(app *fiber.App) {
		app.Use("/notes", conventions.Negotiate(fiber.MIMETextHTML, fiber.MIMEApplicationJSON))
		app.Get("/notes", func(ctx fiber.Ctx) error {
			changes++
			chosen := conventions.Negotiated(ctx)
			ctx.Request().Header.Set("Accept", "image/png")
			return conventions.Render(ctx, conventions.JSON(chosen), pageOf("%s", chosen))
		})
		app.Get("/notes/failing", func(ctx fiber.Ctx) error {
			ctx.Request().Header.Set("Accept", "image/png")
			return models.ErrNotFound
		})
		app.Get("/notes/export", func(ctx fiber.Ctx) error { return conventions.Render(ctx, conventions.JSON("data")) })
		app.Get("/other", func(ctx fiber.Ctx) error { return ctx.SendString("[" + conventions.Negotiated(ctx) + "]") })
	})
	for accept, want := range map[string]string{
		"text/html":                             "text/html",
		"application/json":                      "application/json",
		"text/html;q=0.5, application/json":     "application/json",
		"text/html,application/xml;q=0.9,*/*":   "text/html",
		"*/*":                                   "text/html",
		"":                                      "text/html",
		"application/xml, application/*;q=0.20": "application/json",
	} {
		response := app.Get("/notes", accept).Shows(want)
		if response.Status != 200 || response.Header.Get("Content-Type")[:len(want)] != want || response.Header.Get("Vary") != "Accept" {
			t.Errorf("%q: %s %v", accept, response, response.Header)
		}
	}
	before := changes
	app.Get("/notes", "application/xml").Expect(406).Shows("Problem 406")
	if changes != before {
		t.Error("the action ran before the format was refused")
	}
	app.Get("/notes/failing", conventionstest.JSON).Expect(404).Shows(`{"status":404,"message":"Not Found"}`)
	app.Get("/notes/failing", conventionstest.HTML).Expect(404).Shows("Problem 404")
	app.Get("/notes/export", "text/html, application/json;q=0.5").Shows("data")
	app.Get("/notes/export", conventionstest.HTML).Expect(406)
	app.Get("/other", conventionstest.HTML).Shows("[]")
}

func TestErrorsBecomeResponses(t *testing.T) {
	app := newApp(t, func(app *fiber.App) {
		for path, failure := range map[string]error{
			"/missing":     fmt.Errorf("find note: %w", models.ErrNotFound),
			"/unreadable":  fmt.Errorf("read note: %w", models.BadRequest{Cause: errors.New("send a form")}),
			"/teapot":      fiber.NewError(418, "I'm a teapot"),
			"/unavailable": fiber.ErrServiceUnavailable,
			"/refused":     fiber.NewError(500, "secret detail"),
			"/unexpected":  errors.New("secret detail"),
		} {
			app.Get(path, func(fiber.Ctx) error { return failure })
		}
		app.Get("/panic", func(fiber.Ctx) error { panic("secret detail") })
		app.Get("/panic-with-error", func(fiber.Ctx) error { panic(fiber.NewError(404, "secret detail")) })
		app.Get("/broken-page", func(ctx fiber.Ctx) error {
			return conventions.Render(ctx, conventions.HTML(view(func(context.Context) string { return "" })), conventions.JSON("fine"))
		})
	})
	for path, status := range map[string]int{
		"/missing": 404, "/unreadable": 400, "/no-route": 404, "/teapot": 418, "/unavailable": 503,
		"/refused": 500, "/unexpected": 500, "/panic": 500, "/panic-with-error": 500,
	} {
		app.Get(path, conventionstest.HTML).Expect(status).Shows(fmt.Sprintf("Problem %d", status)).Hides("secret")
		app.Get(path, conventionstest.JSON).Expect(status).Shows(fmt.Sprintf(`"status":%d`, status)).Hides("secret")
		app.Get(path, "image/png").Expect(status).Shows(fmt.Sprintf("Problem %d", status)).Hides("secret")
	}
	app.Get("/unreadable", conventionstest.JSON).Shows(`"message":"send a form"`)
	app.Get("/broken-page", conventionstest.HTML).Expect(500).Shows("Problem 500").Hides("secret")
	app.Send(http.MethodDelete, "/missing", conventionstest.JSON).Expect(405)
}

func TestABrokenErrorPageFallsBackToAPlainOne(t *testing.T) {
	broken := func(conventions.ErrorResponse) []conventions.Format {
		return []conventions.Format{conventions.HTML(view(func(context.Context) string { return "" }))}
	}
	app := conventionstest.New(t, fiber.New(fiber.Config{ErrorHandler: conventions.NewErrorHandler(broken)}))
	app.Get("/", conventionstest.HTML).Expect(404).Shows("404").Hides("secret")
}

func TestANoticeIsShownOnceAfterARedirect(t *testing.T) {
	app := newApp(t, func(app *fiber.App) {
		app.Post("/notes", func(ctx fiber.Ctx) error {
			return conventions.Render(ctx, conventions.Redirect("/notes", "Note saved é."), conventions.JSON("saved"))
		})
		app.Get("/notes", func(ctx fiber.Ctx) error { return conventions.Render(ctx, pageOf("notes"), conventions.JSON("notes")) })
		app.Get("/old", func(ctx fiber.Ctx) error { return ctx.SendString(conventions.Notice(ctx) + "!") })
	})
	app.Get("/notes", conventionstest.HTML).Hides("Note saved")
	saved := app.SubmitForm("/notes", nil).Expect(303)
	app.Follow(saved).Expect(200).Shows("Note saved é.", "notes")
	app.Get("/notes", conventionstest.HTML).Hides("Note saved")
	app.SubmitForm("/notes", nil)
	app.Get("/notes", conventionstest.JSON).Expect(200).Hides("Note saved")
	app.SendJSON(http.MethodPost, "/notes", nil).Hides("Note saved")
	app.Get("/notes", conventionstest.HTML).Hides("Note saved")
	app.SubmitForm("/notes", nil)
	app.Get("/old", conventionstest.HTML).Shows("Note saved é.!")
}
