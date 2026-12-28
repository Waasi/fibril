package conventions_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type member struct{ name string }

type authenticate func(credentials auth.Credentials) (auth.Identity[member], error)

func (authenticate authenticate) Authenticate(_ context.Context, credentials auth.Credentials) (auth.Identity[member], error) {
	return authenticate(credentials)
}

func adaIsSignedIn() auth.Identity[member] {
	return auth.Identity[member]{
		User:    member{"Ada"},
		Session: auth.Session{ID: "secret", FamilyID: "family", UserID: "65a00000000000000000000a", ExpiresAt: time.Now().Add(time.Hour)},
	}
}

func acceptToken(credentials auth.Credentials) (auth.Identity[member], error) {
	if credentials.Bearer == "good" || credentials.Cookies["session"] == "good" {
		return adaIsSignedIn(), nil
	}
	return auth.Identity[member]{}, fmt.Errorf("session: %w", models.ErrNotFound)
}

func newMembersApp(t *testing.T, authenticator auth.Authenticator[member]) conventionstest.App {
	t.Helper()
	return newApp(t, func(app *fiber.App) {
		app.Get("/sign-in/:token", func(ctx fiber.Ctx) error {
			ctx.Cookie(&fiber.Cookie{Name: "session", Value: ctx.Params("token")})
			return nil
		})
		app.Use(conventions.Authenticate(authenticator))
		app.Get("/whoami", func(ctx fiber.Ctx) error {
			user, isSignedIn := conventions.CurrentUser[member](ctx)
			session, hasSession := conventions.CurrentSession(ctx)
			return ctx.SendString(fmt.Sprintf("[%s %v %s %v]", user.name, isSignedIn, session.FamilyID, hasSession))
		})
		app.Get("/wrong-type", func(ctx fiber.Ctx) error {
			user, isSignedIn := conventions.CurrentUser[string](ctx)
			return ctx.SendString(fmt.Sprintf("[%s %v]", user, isSignedIn))
		})
		members := app.Group("/members", conventions.RequireUser("/members/sign-in"))
		members.All("/*", func(ctx fiber.Ctx) error { return conventions.Render(ctx, conventions.JSON("members only")) })
	})
}

func TestAuthenticateReadsTokensAndCookies(t *testing.T) {
	signedIn, nobody := "[Ada true family true]", "[ false  false]"
	app := newMembersApp(t, authenticate(acceptToken))
	app.Get("/whoami", "").Expect(200).Shows(nobody)
	app.WithBearer("good").Get("/whoami", "").Expect(200).Shows(signedIn)
	app.WithBearer("bad").Get("/whoami", "").Expect(200).Shows(nobody)
	app.Get("/whoami", "").Shows(nobody)
	app.Get("/sign-in/bad", "").Expect(200)
	app.Get("/whoami", "").Expect(200).Shows(nobody)
	app.Get("/sign-in/good", "").Expect(200)
	app.Get("/whoami", "").Expect(200).Shows(signedIn)
}

func TestCredentialsComeFromTheRequest(t *testing.T) {
	for _, test := range []struct {
		headers http.Header
		want    string
	}{
		{http.Header{}, " map[]"},
		{http.Header{"Authorization": {"Bearer a.b-c_d=="}}, "a.b-c_d== map[]"},
		{http.Header{"Authorization": {"bearer token"}}, "token map[]"},
		{http.Header{"Authorization": {"Basic token"}}, " map[]"},
		{http.Header{"Authorization": {"Bearer"}}, " map[]"},
		{http.Header{"Authorization": {"Bearer two words"}}, " map[]"},
		{http.Header{"Authorization": {"Bearer one", "Bearer two"}}, " map[]"},
		{http.Header{"Cookie": {"a=1; b=x=y; a=2"}}, " map[a:1 b:x=y]"},
	} {
		var got auth.Credentials
		app := fiber.New()
		app.Use(conventions.Authenticate(authenticate(func(credentials auth.Credentials) (auth.Identity[member], error) {
			got = credentials
			return auth.Identity[member]{}, models.ErrNotFound
		})))
		app.Get("/", func(ctx fiber.Ctx) error {
			for _, name := range []string{"Authorization", "Cookie"} {
				ctx.Request().Header.Set(name, strings.Repeat("#", len(ctx.Get(name))))
			}
			return nil
		})
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header = test.headers
		response, err := app.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if fmt.Sprintf("%s %v", got.Bearer, got.Cookies) != test.want {
			t.Errorf("%v: got %v", test.headers, got)
		}
	}
}

func TestOnlyActiveSessionsAreSignedIn(t *testing.T) {
	for name, end := range map[string]func(session *auth.Session){
		"expired":     func(session *auth.Session) { session.ExpiresAt = time.Now().Add(-time.Second) },
		"invalidated": func(session *auth.Session) { session.InvalidatedAt = time.Now() },
	} {
		t.Run(name, func(t *testing.T) {
			app := newMembersApp(t, authenticate(func(auth.Credentials) (auth.Identity[member], error) {
				identity := adaIsSignedIn()
				end(&identity.Session)
				return identity, nil
			}))
			app.Get("/whoami", "").Expect(200).Shows("[ false  false]")
			app.Get("/members/1", "application/json").Expect(401)
		})
	}
}

func TestFailuresToAuthenticateAreHiddenServerErrors(t *testing.T) {
	complete := adaIsSignedIn()
	incomplete := map[string]auth.Identity[member]{"nothing": {}, "no session ID": complete, "no user ID": complete, "no expiry": complete}
	for name, identity := range incomplete {
		switch name {
		case "no session ID":
			identity.Session.ID = ""
		case "no user ID":
			identity.Session.UserID = ""
		case "no expiry":
			identity.Session.ExpiresAt = time.Time{}
		}
		incomplete[name] = identity
	}
	answers := map[string]authenticate{}
	for name, identity := range incomplete {
		answers[name] = func(auth.Credentials) (auth.Identity[member], error) { return identity, nil }
	}
	for name, failure := range map[string]error{
		"database":    errors.New("secret detail"),
		"bad request": models.BadRequest{Cause: errors.New("secret detail")},
		"status":      fiber.NewError(fiber.StatusTeapot, "secret detail"),
	} {
		answers[name] = func(auth.Credentials) (auth.Identity[member], error) { return complete, failure }
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			app := newMembersApp(t, answer)
			for _, path := range []string{"/whoami", "/members/1"} {
				app.Get(path, "application/json").Expect(500).Hides("secret detail", "Ada", "members only")
			}
		})
	}
}

func TestRequireUserAsksPagesToSignIn(t *testing.T) {
	browser := "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	app := newMembersApp(t, authenticate(acceptToken))
	for _, test := range []struct{ method, path, want string }{
		{"GET", "/members/1", "/members/sign-in?return_to=%2Fmembers%2F1"},
		{"GET", "/members/1?page=2&q=a%26b", "/members/sign-in?return_to=%2Fmembers%2F1%3Fpage%3D2%26q%3Da%2526b"},
		{"GET", "/members/caf%C3%A9%20x", "/members/sign-in?return_to=%2Fmembers%2Fcaf%25C3%25A9%2520x"},
		{"HEAD", "/members/1", "/members/sign-in?return_to=%2Fmembers%2F1"},
		{"POST", "/members/1", "/members/sign-in"},
		{"DELETE", "/members/1?page=2", "/members/sign-in"},
	} {
		response := app.Send(test.method, test.path, browser)
		if response.Status != http.StatusSeeOther || response.Header.Get("Location") != test.want || !strings.Contains(response.Header.Get("Vary"), "Accept") {
			t.Errorf("%s %s: %s %v", test.method, test.path, response, response.Header)
		}
	}
	app.Get("/members/sign-in", browser).Expect(401).Shows("Problem 401")
	app.WithBearer("good").Get("/members/1", "application/json").Expect(200).Shows("members only")
}

func TestRequireUserAnswersAPIsWithAnError(t *testing.T) {
	app := newMembersApp(t, authenticate(acceptToken))
	for _, accept := range []string{"application/json", "*/*", "", "application/xml", "text/html;q=0.5, application/json"} {
		response := app.Get("/members/1", accept).Hides("members only")
		if response.Status != http.StatusUnauthorized || response.Header.Get("WWW-Authenticate") != "Bearer" || response.Header.Get("Location") != "" {
			t.Errorf("%q: %s %v", accept, response, response.Header)
		}
	}
	var problem conventions.ErrorResponse
	app.Get("/members/1", "application/json").Expect(401).Decode(&problem)
	if problem.Status != 401 || problem.Message != "Unauthorized" {
		t.Errorf("got %+v", problem)
	}
}

func TestRequireUserFollowsTheNegotiatedFormat(t *testing.T) {
	app := newApp(t, func(app *fiber.App) {
		app.Use(conventions.Authenticate(authenticate(acceptToken)))
		pages := app.Group("/pages", conventions.Negotiate(fiber.MIMETextHTML, fiber.MIMEApplicationJSON), conventions.RequireUser("/sign-in"))
		pages.Get("/", showNothing)
		app.Get("/data", conventions.RequireUser(""), showNothing)
	})
	app.Get("/pages", "*/*").Expect(303)
	app.Get("/pages", "application/json").Expect(401)
	app.Get("/data", "text/html").Expect(401)
}

func TestRequireUserRefusesEveryoneWithoutAuthenticate(t *testing.T) {
	app := newApp(t, func(app *fiber.App) { app.Get("/", conventions.RequireUser("/sign-in"), showNothing) })
	app.WithBearer("good").Get("/", "application/json").Expect(401)
}

func TestAskingForAnotherUserTypeIsAnError(t *testing.T) {
	app := newMembersApp(t, authenticate(acceptToken))
	app.Get("/wrong-type", "").Expect(200).Shows("[ false]")
	app.WithBearer("good").Get("/wrong-type", "application/json").Expect(500)
}

func showNothing(ctx fiber.Ctx) error { return ctx.SendStatus(fiber.StatusOK) }
