package conventions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models"
)

type greeting struct {
	Name string `json:"name" xml:"name"`
}

type page string

func (content page) Render(_ context.Context, writer io.Writer) error {
	if content == "" {
		return errors.New("secret detail")
	}
	_, err := io.WriteString(writer, string(content))
	return err
}

func request(t *testing.T, app *fiber.App, path, accept string) (int, http.Header, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	response, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header, string(body)
}

func TestCheckAcceptComesBeforeChanges(t *testing.T) {
	changes := 0
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Get("/", func(ctx fiber.Ctx) error {
		if err := CheckAccept(ctx, fiber.MIMETextHTML, fiber.MIMEApplicationJSON); err != nil {
			return err
		}
		changes++
		return ctx.SendStatus(fiber.StatusNoContent)
	})
	for accept, status := range map[string]int{"": 204, "*/*": 204, "text/html": 204, "application/json;q=0.5": 204, "application/xml": 406, "image/png": 406} {
		before := changes
		if got, _, _ := request(t, app, "/", accept); got != status || (changes > before) != (status == 204) {
			t.Errorf("%q: got %d after %d changes", accept, got, changes-before)
		}
	}
}

func newTestApp() *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Get("/", func(ctx fiber.Ctx) error {
		return Render(ctx, HTML(page("<p>Ada</p>")), JSON(greeting{"Ada"}), XML(greeting{"Ada"}))
	})
	app.Get("/json", func(ctx fiber.Ctx) error { return Render(ctx, JSON(greeting{"Ada"})) })
	app.Get("/broken", func(ctx fiber.Ctx) error { return Render(ctx, HTML(page(""))) })
	return app
}

func TestNegotiation(t *testing.T) {
	browser := "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	tests := []struct {
		name, path, accept string
		status             int
		contentType, body  string
	}{
		{"no header", "/", "", 200, "text/html", "<p>Ada</p>"},
		{"browser", "/", browser, 200, "text/html", "<p>Ada</p>"},
		{"json", "/", "application/json", 200, "application/json", `{"name":"Ada"}`},
		{"xml", "/", "application/xml", 200, "application/xml", "<greeting><name>Ada</name></greeting>"},
		{"text xml", "/", "text/xml", 200, "application/xml", "<greeting><name>Ada</name></greeting>"},
		{"unsupported falls back to a json error", "/", "image/png", 406, "application/json", `{"status":406,"message":"Not Acceptable"}`},
		{"html error", "/json", "text/html", 406, "text/html", "<h1>406</h1><p>Not Acceptable</p>"},
		{"xml error", "/missing", "application/xml", 404, "application/xml", "<error><status>404</status>"},
		{"internal details stay private", "/broken", "text/html", 500, "text/html", "<p>Internal Server Error</p>"},
	}
	app := newTestApp()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, header, body := request(t, app, test.path, test.accept)
			if status != test.status || !strings.HasPrefix(header.Get("Content-Type"), test.contentType) || !strings.Contains(body, test.body) {
				t.Errorf("got %d %s %s", status, header.Get("Content-Type"), body)
			}
			if !strings.Contains(header.Get("Vary"), "Accept") {
				t.Errorf("Vary is %q", header.Get("Vary"))
			}
			if strings.Contains(body, "secret") {
				t.Error("response leaks the internal error")
			}
		})
	}
}

func TestShutdownWaitsForRequests(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	app := fiber.New()
	app.Get("/", func(ctx fiber.Ctx) error {
		close(started)
		<-release
		return ctx.SendString("finished")
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- runUntilDone(ctx, app, func() error {
			return app.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true})
		})
	}()
	answered := make(chan string, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err != nil {
			answered <- err.Error()
			return
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		answered <- string(body)
	}()
	<-started
	stop()
	select {
	case err := <-served:
		t.Fatalf("stopped before the request finished: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if got := <-answered; got != "finished" {
		t.Errorf("got %q", got)
	}
	if err := <-served; err != nil {
		t.Error(err)
	}
}

func TestShutdownWaitsForBackgroundTasks(t *testing.T) {
	release, stopped := make(chan struct{}), make(chan struct{})
	app := fiber.New()
	app.Get("/", func(ctx fiber.Ctx) error {
		InBackground(ctx, "wait", func(ctx context.Context) error {
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		return nil
	})
	request(t, app, "/", "")
	expired, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitForBackground(expired, app); !errors.Is(err, context.Canceled) {
		t.Errorf("a wait that ended early: got %v", err)
	}
	served := make(chan error, 1)
	go func() { served <- runUntilDone(expired, app, func() error { <-stopped; return nil }) }()
	defer close(stopped)
	select {
	case err := <-served:
		t.Fatalf("stopped before the task finished: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-served; err != nil && !errors.Is(err, fiber.ErrNotRunning) {
		t.Error(err)
	}
}

func logRequest(ctx fiber.Ctx) error { return ctx.Next() }

func requireAdmin(ctx fiber.Ctx) error { return ctx.Next() }

func showUser(ctx fiber.Ctx) error { return ctx.SendStatus(fiber.StatusOK) }

func TestRoutesListHandlersAndMiddlewares(t *testing.T) {
	app := fiber.New()
	app.Get("/early", showUser)
	app.Use(logRequest)
	app.Use("/admin", requireAdmin)
	app.Get("/users/:id", showUser)
	app.Get("/me", Authenticate[string](nil), RequireUser("/sign-in"), showUser)
	app.Post("/admin/users", requireAdmin, showUser)
	path := filepath.Join(t.TempDir(), "routes.json")
	t.Setenv(RoutesFileVariable, path)
	if err := Serve(app, "unused"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []models.RouteInfo
	if err := json.Unmarshal(content, &got); err != nil {
		t.Fatal(err)
	}
	log, admin, user := "conventions.LogRequest", "conventions.RequireAdmin", "conventions.ShowUser"
	want := []models.RouteInfo{
		{Method: "GET", Path: "/early", Handler: user, Middlewares: []string{}},
		{Method: "GET", Path: "/users/:id", Handler: user, Middlewares: []string{log}},
		{Method: "GET", Path: "/me", Handler: user, Middlewares: []string{log, "conventions.Authenticate", "conventions.RequireUser"}},
		{Method: "POST", Path: "/admin/users", Handler: user, Middlewares: []string{log, admin, admin}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestHandlerNameSkipsClosures(t *testing.T) {
	for symbol, want := range map[string]string{
		"example.com/demo/handlers/user.getUser.func1":         "user.GetUser",
		"example.com/demo/handlers/user.New.getUser.func1":     "user.GetUser",
		"demo/handlers/user.New.getUser.func2.1":               "user.GetUser",
		"main.main.func1":                                      "main.Main",
		"example.com/demo/conventions.Authenticate[...].func1": "conventions.Authenticate",
		"example.com/demo/handlers/user.list[...]":             "user.List",
	} {
		if got := handlerName(symbol); got != want {
			t.Errorf("%s: got %s", symbol, got)
		}
	}
}

func TestRedirectsCarryANoticeOnce(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Post("/", func(ctx fiber.Ctx) error {
		return Render(ctx.Status(fiber.StatusCreated), Redirect("/next", "Saved é."), JSON(greeting{"Ada"}))
	})
	app.Delete("/", func(ctx fiber.Ctx) error { return Render(ctx, NoContent()) })
	app.Get("/next", func(ctx fiber.Ctx) error { return ctx.SendString("[" + Notice(ctx) + "]") })
	send := func(method, path, accept, cookie string) *http.Response {
		t.Helper()
		request := httptest.NewRequest(method, path, nil)
		request.Header.Set("Accept", accept)
		request.Header.Set("Cookie", cookie)
		response, err := app.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = response.Body.Close() })
		return response
	}
	saved := send(http.MethodPost, "/", "text/html", "")
	if saved.StatusCode != http.StatusSeeOther || saved.Header.Get("Location") != "/next" || len(saved.Cookies()) != 1 {
		t.Fatalf("got %d %v", saved.StatusCode, saved.Header)
	}
	shown := send(http.MethodGet, "/next", "text/html", saved.Cookies()[0].Name+"="+saved.Cookies()[0].Value)
	if body, _ := io.ReadAll(shown.Body); string(body) != "[Saved é.]" || len(shown.Cookies()) != 1 || shown.Cookies()[0].Value != "" {
		t.Errorf("got %s %v", body, shown.Cookies())
	}
	if body, _ := io.ReadAll(send(http.MethodGet, "/next", "text/html", "").Body); string(body) != "[]" {
		t.Errorf("without a notice: %s", body)
	}
	if created := send(http.MethodPost, "/", "application/json", ""); created.StatusCode != http.StatusCreated || len(created.Cookies()) != 0 {
		t.Errorf("json: %d %v", created.StatusCode, created.Cookies())
	}
	if deleted := send(http.MethodDelete, "/", "application/json", ""); deleted.StatusCode != http.StatusNoContent {
		t.Errorf("delete: %d", deleted.StatusCode)
	}
}

func TestOnlyTheSameOriginMayChangeThings(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Use(SameOrigin())
	app.All("/", func(ctx fiber.Ctx) error { return ctx.SendString("done") })
	for _, test := range []struct {
		method, origin, site string
		status               int
	}{
		{"POST", "http://example.com", "same-origin", 200},
		{"POST", "http://example.com", "", 200},
		{"POST", "", "", 200},
		{"GET", "https://evil.test", "cross-site", 200},
		{"POST", "https://evil.test", "cross-site", 403},
		{"POST", "https://evil.test", "", 403},
		{"POST", "null", "", 403},
		{"DELETE", "https://other.example.com", "same-site", 403},
	} {
		request := httptest.NewRequest(test.method, "http://example.com/", nil)
		for name, value := range map[string]string{"Origin": test.origin, "Sec-Fetch-Site": test.site} {
			if value != "" {
				request.Header.Set(name, value)
			}
		}
		response, err := app.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != test.status {
			t.Errorf("%+v: got %d", test, response.StatusCode)
		}
	}
}
