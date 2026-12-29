package conventionstest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
)

func (app App) From(origin string) App {
	app.origin = origin
	return app
}

func (app App) WithBearer(token string) App {
	app.authorization = "Bearer " + token
	return app
}

func (app App) Get(path, accept string) Response {
	app.t.Helper()
	return app.Send(http.MethodGet, path, accept)
}

func (app App) Send(method, path, accept string) Response {
	app.t.Helper()
	return app.send(request{method: method, path: path, accept: accept})
}

func (app App) SubmitForm(path string, form url.Values) Response {
	app.t.Helper()
	return app.send(request{method: http.MethodPost, path: path, accept: HTML, contentType: formType, body: form.Encode()})
}

func (app App) SendJSON(method, path string, body any) Response {
	app.t.Helper()
	content, err := json.Marshal(body)
	if err != nil {
		app.t.Fatal(err)
	}
	return app.send(request{method: method, path: path, accept: JSON, contentType: JSON, body: string(content)})
}

func (app App) Follow(response Response) Response {
	app.t.Helper()
	location := response.Header.Get("Location")
	if location == "" {
		app.t.Fatalf("%s redirects nowhere", response)
	}
	return app.Get(location, HTML)
}

func (app App) send(wanted request) Response {
	app.t.Helper()
	sent := httptest.NewRequest(wanted.method, ownOrigin+wanted.path, strings.NewReader(wanted.body))
	for name, value := range map[string]string{"Accept": wanted.accept, "Content-Type": wanted.contentType, "Authorization": app.authorization, "Origin": app.origin, "Sec-Fetch-Site": app.site()} {
		if value != "" {
			sent.Header.Set(name, value)
		}
	}
	for _, cookie := range app.cookies.Cookies(secured(sent.URL)) {
		sent.AddCookie(cookie)
	}
	received, err := app.app.Test(sent, fiber.TestConfig{Timeout: timeout, FailOnTimeout: true})
	if err != nil {
		app.t.Fatal(err)
	}
	defer func() { _ = received.Body.Close() }()
	body, err := io.ReadAll(received.Body)
	if err != nil {
		app.t.Fatal(err)
	}
	app.cookies.SetCookies(secured(sent.URL), received.Cookies())
	if err := conventions.WaitForBackground(app.t.Context(), app.app); err != nil {
		app.t.Fatal(err)
	}
	return Response{
		Status: received.StatusCode, Header: received.Header, Body: string(body),
		t: app.t, name: wanted.method + " " + wanted.path, accept: wanted.accept,
	}
}

func secured(address *url.URL) *url.URL {
	secure := *address
	secure.Scheme = "https"
	return &secure
}

func (app App) site() string {
	if app.origin == ownOrigin {
		return "same-origin"
	}
	return "cross-site"
}

func Page(t testing.TB, component conventions.Component) Response {
	t.Helper()
	var page strings.Builder
	if err := component.Render(t.Context(), &page); err != nil {
		t.Fatal(err)
	}
	return Response{
		Status: http.StatusOK, Header: http.Header{"Content-Type": {HTML}}, Body: page.String(),
		t: t, name: "the page", accept: HTML,
	}
}
