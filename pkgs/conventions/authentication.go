package conventions

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func Authenticate[User any](authenticator auth.Authenticator[User]) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		identity, err := authenticator.Authenticate(ctx.Context(), credentialsOf(ctx))
		switch {
		case errors.Is(err, models.ErrNotFound):
			return ctx.Next()
		case err != nil:
			return fmt.Errorf("%w: %s", ErrAuthentication, err.Error())
		case identity.Session.ID == "" || identity.Session.UserID.IsZero() || identity.Session.ExpiresAt.IsZero():
			return fmt.Errorf("%w: the authenticator returned a session without an ID, a user ID or an expiry", ErrAuthentication)
		case identity.Session.IsActive(time.Now()):
			fiber.Locals(ctx, userKey{}, any(identity.User))
			fiber.Locals(ctx, sessionKey{}, identity.Session)
			if identity.Cookie != (auth.Cookie{}) {
				SetSessionCookie(ctx, identity.Cookie)
			}
		}
		return ctx.Next()
	}
}

func RequireUser(signInPath string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		if _, isSignedIn := CurrentSession(ctx); isSignedIn {
			return ctx.Next()
		}
		ctx.Vary(fiber.HeaderAccept)
		if signInPath == "" || ctx.Path() == signInPath || !wantsPage(ctx) {
			ctx.Set(fiber.HeaderWWWAuthenticate, bearerScheme)
			return fiber.ErrUnauthorized
		}
		destination := signInPath
		if ctx.Method() == http.MethodGet || ctx.Method() == http.MethodHead {
			destination += "?" + url.Values{ReturnParameter: {string(ctx.Request().URI().RequestURI())}}.Encode()
		}
		return ctx.Redirect().Status(http.StatusSeeOther).To(destination)
	}
}

func CurrentUser[User any](ctx fiber.Ctx) (User, bool) {
	var nobody User
	signedIn := ctx.Locals(userKey{})
	if signedIn == nil {
		return nobody, false
	}
	user, ok := signedIn.(User)
	if !ok {
		panic(fmt.Sprintf("the signed-in user is a %T, not a %T", signedIn, nobody))
	}
	return user, true
}

func CurrentSession(ctx fiber.Ctx) (auth.Session, bool) {
	session, isSignedIn := ctx.Locals(sessionKey{}).(auth.Session)
	return session, isSignedIn
}

func credentialsOf(ctx fiber.Ctx) auth.Credentials {
	credentials := auth.Credentials{Cookies: map[string]string{}}
	if token, err := bearerToken.Extract(ctx); err == nil {
		credentials.Bearer = strings.Clone(token)
	}
	for name, value := range ctx.Request().Header.Cookies() {
		if _, isRepeated := credentials.Cookies[string(name)]; !isRepeated {
			credentials.Cookies[string(name)] = string(value)
		}
	}
	return credentials
}

func wantsPage(ctx fiber.Ctx) bool {
	accepted := Negotiated(ctx)
	if accepted == "" {
		accepted = ctx.Accepts(fiber.MIMEApplicationJSON, fiber.MIMETextHTML)
	}
	return accepted == fiber.MIMETextHTML
}
