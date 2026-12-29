package password_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password"
	"github.com/waasi/fibril/pkgs/password/tokens"
)

type tokenFixture struct {
	password.TokenProvider[member]
	fixture fixture
	keys    tokens.Keys
}

type offlineSessions struct {
	auth.Sessions
	find   error
	rotate error
	family error
}

type offlineAccounts struct {
	password.Accounts[member]
}

func (offlineAccounts) FindByID(context.Context, models.ID) (member, error) {
	return member{}, errOffline
}

func (sessions offlineSessions) Find(ctx context.Context, id string) (auth.Session, error) {
	if sessions.find != nil {
		return auth.Session{}, sessions.find
	}
	return sessions.Sessions.Find(ctx, id)
}

func (sessions offlineSessions) Rotate(ctx context.Context, token string, expiresAt time.Time) (auth.Session, error) {
	if sessions.rotate != nil {
		return auth.Session{}, sessions.rotate
	}
	return sessions.Sessions.Rotate(ctx, token, expiresAt)
}

func (sessions offlineSessions) InvalidateFamily(ctx context.Context, id string) error {
	if sessions.family != nil {
		return sessions.family
	}
	return sessions.Sessions.InvalidateFamily(ctx, id)
}

func newTokenFixture(t *testing.T, check string) tokenFixture {
	t.Helper()
	keys, err := tokens.New(tokens.Settings{Key: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))), Issuer: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	fixture := newFixture(t)
	provider, err := password.NewTokens(fixture.Provider, keys, check)
	if err != nil {
		t.Fatal(err)
	}
	return tokenFixture{provider, fixture, keys}
}

func (fixture tokenFixture) with(sessions auth.Sessions) tokenFixture {
	fixture.fixture.t.Helper()
	fixture.fixture.stores.Sessions = sessions
	provider, err := password.NewTokens(fixture.fixture.rebuilt().Provider, fixture.keys, "")
	if err != nil {
		fixture.fixture.t.Fatal(err)
	}
	fixture.TokenProvider = provider
	return fixture
}

func (fixture tokenFixture) signUp() auth.Tokens {
	fixture.fixture.t.Helper()
	issued, err := fixture.SignUp(fixture.fixture.t.Context(), email, first)
	if err != nil {
		fixture.fixture.t.Fatal(err)
	}
	return issued
}

func (fixture tokenFixture) refresh(issued auth.Tokens) auth.Tokens {
	fixture.fixture.t.Helper()
	renewed, err := fixture.Refresh(fixture.fixture.t.Context(), issued.RefreshToken)
	if err != nil {
		fixture.fixture.t.Fatal(err)
	}
	return renewed
}

func (fixture tokenFixture) identify(access string) (auth.Identity[member], error) {
	return fixture.Authenticate(fixture.fixture.t.Context(), auth.Credentials{Bearer: access})
}

func (fixture tokenFixture) sessionOf(issued auth.Tokens) auth.Session {
	fixture.fixture.t.Helper()
	identity, err := fixture.identify(issued.AccessToken)
	if err != nil || identity.User.Email == "" || identity.Cookie != (auth.Cookie{}) {
		fixture.fixture.t.Fatalf("got %+v, %v", identity, err)
	}
	return identity.Session
}

func (fixture tokenFixture) expectSignedOut(issued auth.Tokens) {
	fixture.fixture.t.Helper()
	if identity, err := fixture.identify(issued.AccessToken); !errors.Is(err, models.ErrNotFound) || identity.User != (member{}) {
		fixture.fixture.t.Errorf("the access token still works: %+v, %v", identity, err)
	}
	if again, err := fixture.Refresh(fixture.fixture.t.Context(), issued.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) || errors.Is(err, models.ErrNotFound) || again != (auth.Tokens{}) {
		fixture.fixture.t.Errorf("the refresh token still works: %+v, %v", again, err)
	}
}

func TestSigningInForTokens(t *testing.T) {
	fixture := newTokenFixture(t, "")
	created := fixture.signUp()
	if created.TokenType != "Bearer" || created.ExpiresIn != 15*60 || created.RefreshToken == "" {
		t.Errorf("got %+v", created)
	}
	signedIn, err := fixture.SignIn(t.Context(), " ADA@example.com ", first)
	if err != nil {
		t.Fatal(err)
	}
	one, other := fixture.sessionOf(created), fixture.sessionOf(signedIn)
	if one.Kind != auth.APISession || one.ID == other.ID || one.FamilyID == other.FamilyID || one.UserID != other.UserID {
		t.Errorf("got %+v and %+v", one, other)
	}
	if left := time.Until(one.ExpiresAt); left > 15*time.Minute {
		t.Errorf("the identity lasts %s", left)
	}
	for name, try := range map[string]func() (auth.Tokens, error){
		"wrong password": func() (auth.Tokens, error) { return fixture.SignIn(t.Context(), email, second) },
		"unknown email":  func() (auth.Tokens, error) { return fixture.SignIn(t.Context(), "eve@example.com", first) },
	} {
		if issued, err := try(); !errors.Is(err, auth.ErrWrongCredentials) || issued != (auth.Tokens{}) {
			t.Errorf("%s: got %+v, %v", name, issued, err)
		}
	}
	if issued, err := fixture.SignUp(t.Context(), email, first); !errors.Is(err, auth.ErrEmailTaken) || issued != (auth.Tokens{}) {
		t.Errorf("got %+v, %v", issued, err)
	}
}

func TestRefreshingReplacesBothTokens(t *testing.T) {
	fixture := newTokenFixture(t, password.CheckAlways)
	created := fixture.signUp()
	before := fixture.sessionOf(created)
	renewed := fixture.refresh(created)
	after := fixture.sessionOf(renewed)
	if after.ID == before.ID || after.FamilyID != before.FamilyID || after.UserID != before.UserID || renewed.RefreshToken == created.RefreshToken {
		t.Errorf("got %+v after %+v", after, before)
	}
	if _, err := fixture.identify(created.AccessToken); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("the old access token still works: %v", err)
	}
	if _, err := fixture.Refresh(t.Context(), created.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) || !errors.Is(err, auth.ErrReusedToken) {
		t.Errorf("used twice: got %v", err)
	}
	fixture.expectSignedOut(renewed)
}

func TestAccessTokensCanLastUntilTheNextRefresh(t *testing.T) {
	fixture := newTokenFixture(t, password.CheckOnRefresh)
	created := fixture.signUp()
	fixture.refresh(created)
	session := fixture.sessionOf(created)
	if err := fixture.fixture.members.Delete(t.Context(), session.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.identify(created.AccessToken); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("a deleted user is signed in: %v", err)
	}
}

func TestSigningOutEndsTheFamily(t *testing.T) {
	for name, signOut := range map[string]func(fixture tokenFixture, issued auth.Tokens) error{
		"with the refresh token": func(fixture tokenFixture, issued auth.Tokens) error {
			return fixture.SignOut(t.Context(), auth.Session{}, issued.RefreshToken)
		},
		"with the access token": func(fixture tokenFixture, issued auth.Tokens) error {
			return fixture.SignOut(t.Context(), fixture.sessionOf(issued), "")
		},
		"with both": func(fixture tokenFixture, issued auth.Tokens) error {
			return fixture.SignOut(t.Context(), fixture.sessionOf(issued), issued.RefreshToken)
		},
	} {
		fixture := newTokenFixture(t, "")
		issued := fixture.refresh(fixture.signUp())
		other, err := fixture.SignIn(t.Context(), email, first)
		if err != nil {
			t.Fatal(err)
		}
		if err := signOut(fixture, issued); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		fixture.expectSignedOut(issued)
		fixture.sessionOf(other)
		if err := errors.Join(fixture.SignOut(t.Context(), auth.Session{}, issued.RefreshToken), fixture.SignOut(t.Context(), auth.Session{}, "nope"), fixture.SignOut(t.Context(), auth.Session{}, "")); err != nil {
			t.Errorf("%s: signing out again: %v", name, err)
		}
	}
}

func TestChangingAccountsRenewsTokens(t *testing.T) {
	for name, change := range map[string]func(provider auth.TokenSignIn, session auth.Session) (auth.Tokens, error){
		"password": func(provider auth.TokenSignIn, session auth.Session) (auth.Tokens, error) {
			return provider.ChangePassword(t.Context(), session, first, second)
		},
		"email": func(provider auth.TokenSignIn, session auth.Session) (auth.Tokens, error) {
			return provider.ChangeEmail(t.Context(), session, first, "new@example.com")
		},
	} {
		for _, kind := range []auth.Kind{auth.APISession, auth.PageSession} {
			fixture := newTokenFixture(t, "")
			created := fixture.signUp()
			session := fixture.sessionOf(created)
			session.Kind = kind
			renewed, err := change(fixture, session)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			fixture.sessionOf(renewed)
			fixture.fixture.expectActive(session.UserID, 1)
			fixture.expectSignedOut(created)
		}
	}
}

func TestChangingAccountsWithATokenCanStartAPageSession(t *testing.T) {
	fixture := newTokenFixture(t, "")
	session := fixture.sessionOf(fixture.signUp())
	cookie, err := fixture.fixture.ChangePassword(t.Context(), session, first, second)
	if err != nil {
		t.Fatal(err)
	}
	fixture.fixture.sessionOf(cookie)
	if cookie, err = fixture.fixture.ChangeEmail(t.Context(), session, second, "new@example.com"); err != nil {
		t.Fatal(err)
	}
	fixture.fixture.sessionOf(cookie)
}

func TestOnlyTokensOfActiveSessionsAreAccepted(t *testing.T) {
	fixture := newTokenFixture(t, "")
	created := fixture.signUp()
	session := fixture.sessionOf(created)
	cookie, err := fixture.fixture.SignIn(t.Context(), email, first)
	if err != nil {
		t.Fatal(err)
	}
	page := fixture.fixture.sessionOf(cookie)
	for name, claimed := range map[string]auth.Session{
		"a page session": page,
		"another user":   {ID: session.ID, FamilyID: session.FamilyID, UserID: "65a0000000000000000000ff", ExpiresAt: session.ExpiresAt},
		"another family": {ID: session.ID, FamilyID: page.FamilyID, UserID: session.UserID, ExpiresAt: session.ExpiresAt},
		"no session":     {ID: "nope", FamilyID: session.FamilyID, UserID: session.UserID, ExpiresAt: session.ExpiresAt},
	} {
		access, _, err := fixture.keys.Issue(claimed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fixture.identify(access); !errors.Is(err, models.ErrNotFound) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	both := auth.Credentials{Bearer: "nope", Cookies: map[string]string{auth.SessionCookie: cookie.Value}}
	if _, err := fixture.Authenticate(t.Context(), both); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("a wrong token fell back to the cookie: %v", err)
	}
	both.Bearer = ""
	if identity, err := fixture.Authenticate(t.Context(), both); err != nil || identity.Session.Kind != auth.PageSession {
		t.Errorf("the cookie alone: got %+v, %v", identity, err)
	}
	api := auth.Credentials{Cookies: map[string]string{auth.SessionCookie: session.ID}}
	if _, err := fixture.Authenticate(t.Context(), api); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("the ID in a token works as a cookie: %v", err)
	}
}

func TestDeletedUsersCannotRefresh(t *testing.T) {
	fixture := newTokenFixture(t, "")
	created := fixture.signUp()
	user := fixture.sessionOf(created).UserID
	if err := fixture.fixture.members.Delete(t.Context(), user); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.with(offlineSessions{Sessions: fixture.fixture.stores.Sessions, family: errOffline}).Refresh(t.Context(), created.RefreshToken); !errors.Is(err, errOffline) || errors.Is(err, auth.ErrInvalidRefresh) {
		t.Errorf("the family is still active: %v", err)
	}
	fixture = newTokenFixture(t, "")
	created = fixture.signUp()
	user = fixture.sessionOf(created).UserID
	if err := fixture.fixture.members.Delete(t.Context(), user); err != nil {
		t.Fatal(err)
	}
	fixture.expectSignedOut(created)
	fixture.fixture.expectActive(user, 0)
}

func TestAFailingStoreIsNotAWrongToken(t *testing.T) {
	fixture := newTokenFixture(t, "")
	created := fixture.signUp()
	session := fixture.sessionOf(created)
	offline := fixture.with(offlineSessions{Sessions: fixture.fixture.stores.Sessions, find: errOffline, rotate: errOffline, family: errOffline})
	_, identifyErr := offline.identify(created.AccessToken)
	_, refreshErr := offline.Refresh(t.Context(), created.RefreshToken)
	for name, err := range map[string]error{
		"authenticate":          identifyErr,
		"refresh":               refreshErr,
		"sign out":              offline.SignOut(t.Context(), session, ""),
		"sign out with a token": offline.SignOut(t.Context(), auth.Session{}, created.RefreshToken),
	} {
		if !errors.Is(err, errOffline) || errors.Is(err, auth.ErrInvalidRefresh) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAFailingAccountStoreIsNotAWrongToken(t *testing.T) {
	fixture := newTokenFixture(t, "")
	created := fixture.signUp()
	user := fixture.sessionOf(created).UserID
	fixture.fixture.stores.Accounts = offlineAccounts{fixture.fixture.stores.Accounts}
	offline := fixture.with(fixture.fixture.stores.Sessions)
	if identity, err := offline.identify(created.AccessToken); !errors.Is(err, errOffline) || errors.Is(err, models.ErrNotFound) || identity.User != (member{}) {
		t.Errorf("authenticate: got %+v, %v", identity, err)
	}
	if issued, err := offline.Refresh(t.Context(), created.RefreshToken); !errors.Is(err, errOffline) || errors.Is(err, auth.ErrInvalidRefresh) || issued != (auth.Tokens{}) {
		t.Errorf("refresh: got %+v, %v", issued, err)
	}
	fixture.fixture.expectActive(user, 1)
}

func TestTheSessionCheckIsNamed(t *testing.T) {
	fixture := newTokenFixture(t, "")
	_, err := password.NewTokens(fixture.fixture.Provider, fixture.keys, "never")
	if invalid, _ := errors.AsType[tokens.InvalidSetting](err); invalid.Name != "Check" || !errors.Is(err, password.ErrInvalidSettings) {
		t.Errorf("got %v", err)
	}
	if keys, err := fixture.PublicKeys(); !errors.Is(err, models.ErrNotFound) || keys != nil {
		t.Errorf("a shared secret has public keys: %s, %v", keys, err)
	}
}
