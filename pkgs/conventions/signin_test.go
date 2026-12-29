package conventions_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func renewedIdentity(auth.Credentials) (auth.Identity[member], error) {
	identity := adaIsSignedIn()
	identity.Cookie = auth.Cookie{Value: "renewed", ExpiresAt: time.Now().Add(time.Hour), IsSecure: true}
	return identity, nil
}

func sessionCookie(t *testing.T, response conventionstest.Response) *http.Cookie {
	t.Helper()
	cookies := (&http.Response{Header: response.Header}).Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" {
		t.Fatalf("got cookies %v", cookies)
	}
	return cookies[0]
}

func TestTheSessionCookieIsOutOfReachOfScriptsAndOtherSites(t *testing.T) {
	expiresAt := time.Now().Add(time.Hour)
	for _, isSecure := range []bool{true, false} {
		app := newApp(t, func(app *fiber.App) {
			app.Get("/", func(ctx fiber.Ctx) error {
				conventions.SetSessionCookie(ctx, auth.Cookie{Value: "abc", ExpiresAt: expiresAt, IsSecure: isSecure})
				return nil
			})
			app.Get("/session", func(ctx fiber.Ctx) error { return ctx.SendString("[" + ctx.Cookies("session") + "]") })
			app.Get("/out", func(ctx fiber.Ctx) error {
				conventions.SetSessionCookie(ctx, auth.Cookie{IsSecure: isSecure})
				return nil
			})
		})
		response := app.Get("/", "").Expect(200)
		cookie := sessionCookie(t, response)
		if cookie.Value != "abc" || !cookie.HttpOnly || cookie.Secure != isSecure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" || cookie.Expires.Sub(expiresAt).Abs() > time.Second {
			t.Errorf("got %+v", cookie)
		}
		if got := response.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("a cache may keep the cookie: %q", got)
		}
		app.Get("/session", "").Shows("[abc]")
		app.Get("/out", "").Expect(200)
		app.Get("/session", "").Shows("[]")
	}
}

func TestAuthenticateSendsRenewedCookiesUnlessTheHandlerReplacesThem(t *testing.T) {
	app := newApp(t, func(app *fiber.App) {
		app.Use(conventions.Authenticate(authenticate(renewedIdentity)))
		app.Get("/", showNothing)
		app.Get("/out", func(ctx fiber.Ctx) error {
			conventions.SetSessionCookie(ctx, auth.Cookie{IsSecure: true})
			return nil
		})
	})
	if cookie := sessionCookie(t, app.Get("/", "")); cookie.Value != "renewed" || !cookie.Secure {
		t.Errorf("got %+v", cookie)
	}
	if cookie := sessionCookie(t, app.Get("/out", "")); cookie.Value != "" || cookie.Expires.After(time.Now()) {
		t.Errorf("got %+v", cookie)
	}
	if cookies := newMembersApp(t, authenticate(acceptToken)).WithBearer("good").Get("/whoami", "").Header.Values("Set-Cookie"); len(cookies) != 0 {
		t.Errorf("a session that was not renewed sets %v", cookies)
	}
}

func TestPeopleOnlyReturnToPagesOfThisSite(t *testing.T) {
	app := newApp(t, func(app *fiber.App) {
		answer := func(ctx fiber.Ctx) error { return ctx.SendString("<" + conventions.ReturnPath(ctx, "/home") + ">") }
		app.Get("/", answer)
		app.Post("/", answer)
	})
	for path, want := range map[string]string{
		"/invoices":              "/invoices",
		"/invoices?page=2&a=b#c": "/invoices?page=2&a=b#c",
		"/a//b":                  "/a//b",
		"/":                      "/",
		"":                       "/home",
		"invoices":               "/home",
		"https://evil.example":   "/home",
		"//evil.example":         "/home",
		"///evil.example":        "/home",
		`/\evil.example`:         "/home",
		`\\evil.example`:         "/home",
		`/a\b`:                   "/home",
		"/\t/evil.example":       "/home",
		"/\n/evil.example":       "/home",
		"/\r\nSet-Cookie: a=b":   "/home",
		" //evil.example":        "/home",
		"javascript:alert(1)":    "/home",
	} {
		form := url.Values{conventions.ReturnParameter: {path}}
		for method, response := range map[string]conventionstest.Response{"GET": app.Get("/?"+form.Encode(), ""), "POST": app.SubmitForm("/", form)} {
			if response.Body != "<"+want+">" {
				t.Errorf("%s %q: got %s, want %s", method, path, response.Body, want)
			}
		}
	}
}

func TestFormValuesOutliveTheRequest(t *testing.T) {
	var kept string
	app := newApp(t, func(app *fiber.App) {
		app.Post("/", func(ctx fiber.Ctx) error {
			kept = conventions.FormValue(ctx, "email")
			ctx.Request().PostArgs().Set("email", strings.Repeat("#", len(kept)))
			return ctx.SendStatus(http.StatusNoContent)
		})
	})
	app.SubmitForm("/", url.Values{"email": {"ada@example.com"}}).Expect(204)
	if kept != "ada@example.com" {
		t.Errorf("got %q", kept)
	}
}

func TestValuesComeFromTheBodyOfEveryKindOfForm(t *testing.T) {
	routes := fiber.New(fiber.Config{ErrorHandler: conventions.ErrorHandler})
	routes.Use(conventions.CheckBody())
	routes.Post("/", func(ctx fiber.Ctx) error { return ctx.SendString("<" + conventions.FormValue(ctx, "email") + ">") })
	multipart := "--x\r\nContent-Disposition: form-data; name=\"email\"\r\n\r\nada\r\n--x--\r\n"
	for name, test := range map[string]struct {
		contentType, body string
		status            int
		want              string
	}{
		"a form":            {"application/x-www-form-urlencoded", "email=ada", 200, "<ada>"},
		"a multipart form":  {"multipart/form-data; boundary=x", multipart, 200, "<ada>"},
		"JSON":              {"application/json; charset=utf-8", `{"email":"ada"}`, 200, "<ada>"},
		"JSON without it":   {"application/json", `{"Email":"ada"}`, 200, "<>"},
		"JSON of a number":  {"application/json", `{"email":5}`, 200, "<>"},
		"a form without it": {"application/x-www-form-urlencoded", "name=ada", 200, "<>"},
		"parts without it":  {"multipart/form-data; boundary=x", strings.ReplaceAll(multipart, "email", "name"), 200, "<>"},
		"nothing":           {"", "", 200, "<>"},
		"broken JSON":       {"application/json", `{"email":`, 400, "JSON object"},
		"a JSON list":       {"application/json", `["email"]`, 400, "JSON object"},
		"a JSON null":       {"application/json", `null`, 400, "JSON object"},
		"text":              {"text/plain", "email=ada", 415, "a form or JSON"},
		"no type":           {"", "email=ada", 415, "a form or JSON"},
	} {
		request := httptest.NewRequest(http.MethodPost, "/?email=query", strings.NewReader(test.body))
		request.Header.Set("Content-Type", test.contentType)
		response, err := routes.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		if err := errors.Join(err, response.Body.Close()); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != test.status || !strings.Contains(string(body), test.want) {
			t.Errorf("%s: got %d %s", name, response.StatusCode, body)
		}
	}
}

func TestLimitedRequestsAreRefusedPerKey(t *testing.T) {
	app := newApp(t, func(app *fiber.App) {
		limit := conventions.LimitRequests(2, time.Minute, func(ctx fiber.Ctx) string { return conventions.FormValue(ctx, "email") })
		app.Post("/", limit, func(ctx fiber.Ctx) error { return ctx.SendStatus(http.StatusNoContent) })
	})
	ada, grace := url.Values{"email": {"ada@example.com"}}, url.Values{"email": {"grace@example.com"}}
	for range 2 {
		app.SubmitForm("/", ada).Expect(204)
	}
	refused := app.SubmitForm("/", ada).Expect(429).Shows("Problem 429")
	if wait := refused.Header.Get("Retry-After"); wait == "" || wait == "0" || strings.Contains(refused.Body, "ada") {
		t.Errorf("retry after %q: %s", wait, refused)
	}
	app.SubmitForm("/", grace).Expect(204)
	app.SendJSON(http.MethodPost, "/", map[string]string{"email": "ada@example.com"}).Expect(429).Shows(`"status":429`)
}

func TestLimitsThatAllowNothingAreMistakes(t *testing.T) {
	for name, limit := range map[string]func(){
		"no requests": func() { conventions.LimitRequests(0, time.Minute, nil) },
		"no window":   func() { conventions.LimitRequests(1, time.Millisecond, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("the limit was accepted")
				}
			}()
			limit()
		})
	}
}

func TestClientsAreKnownByTheirAddress(t *testing.T) {
	const peer = "0.0.0.0"
	for _, test := range []struct {
		name, trusted string
		forwarded     []string
		want          string
	}{
		{"no proxy", "", nil, peer},
		{"a header nobody vouches for", "", []string{"203.0.113.7"}, peer},
		{"another proxy", "10.0.0.0/8", []string{"203.0.113.7"}, peer},
		{"one proxy", peer, []string{"203.0.113.7"}, "203.0.113.7"},
		{"one proxy without a header", peer, nil, peer},
		{"an address the client made up", peer, []string{"198.51.100.1, 203.0.113.7"}, "203.0.113.7"},
		{"two proxies", "0.0.0.0, 10.0.0.0/8", []string{"198.51.100.1, 203.0.113.7, 10.1.2.3"}, "203.0.113.7"},
		{"two headers", "0.0.0.0/32,10.0.0.0/8", []string{"203.0.113.7", "10.1.2.3"}, "203.0.113.7"},
		{"only proxies", "0.0.0.0,10.0.0.0/8", []string{"10.1.2.3"}, "10.1.2.3"},
		{"nonsense", peer, []string{"203.0.113.7, unknown"}, peer},
		{"a port", peer, []string{"203.0.113.7:4711"}, "203.0.113.7"},
		{"IPv6", peer, []string{"2001:db8:1:2:3:4:5:6"}, "2001:db8:1:2::/64"},
		{"IPv6 with a port", peer, []string{"[2001:db8:1:2::9]:4711"}, "2001:db8:1:2::/64"},
		{"mapped IPv4", peer, []string{"::ffff:203.0.113.7"}, "203.0.113.7"},
	} {
		proxies, err := conventions.ParseProxies(test.trusted)
		if err != nil {
			t.Fatal(err)
		}
		app := fiber.New()
		var got string
		app.Get("/", func(ctx fiber.Ctx) error {
			got = proxies.ClientNetwork(ctx)
			return nil
		})
		sent := httptest.NewRequest(http.MethodGet, "/", nil)
		sent.Header["X-Forwarded-For"] = test.forwarded
		response, err := app.Test(sent)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if got != test.want {
			t.Errorf("%s: got %s, want %s", test.name, got, test.want)
		}
	}
	for _, list := range []string{"proxy", "10.0.0.0/33", "10.0.0.1;10.0.0.2", "*"} {
		if _, err := conventions.ParseProxies(list); err == nil || !strings.Contains(err.Error(), list) {
			t.Errorf("%q: got %v", list, err)
		}
	}
}

func TestTestsWaitForBackgroundTasks(t *testing.T) {
	var finished []string
	app := newApp(t, func(app *fiber.App) {
		app.Post("/:name", func(ctx fiber.Ctx) error {
			name := strings.Clone(ctx.Params("name"))
			conventions.InBackground(ctx, name, func(ctx context.Context) error {
				if deadline, hasDeadline := ctx.Deadline(); !hasDeadline || time.Until(deadline) > time.Minute {
					t.Errorf("the task may run until %v", deadline)
				}
				pause, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
				defer cancel()
				<-pause.Done()
				if name == "panic" {
					panic(name)
				}
				finished = append(finished, name)
				return ctx.Err()
			})
			return ctx.SendStatus(http.StatusAccepted)
		})
	})
	for _, name := range []string{"one", "panic", "two"} {
		app.SubmitForm("/"+name, nil).Expect(202)
	}
	if strings.Join(finished, " ") != "one two" {
		t.Errorf("finished %v", finished)
	}
}
