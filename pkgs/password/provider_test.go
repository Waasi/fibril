package password_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password"
)

const (
	email  = "ada@example.com"
	first  = "correct horse battery"
	second = "staple battery horse"
	third  = "horse staple correct"
)

var (
	cheap      = password.Cost{Memory: 64, Passes: 1, Threads: 1}
	errOffline = errors.New("offline")
)

type fixture struct {
	password.Provider[member]
	t        *testing.T
	members  members
	stores   password.Stores[member]
	settings password.Settings
}

type passwords struct {
	auth.Passwords
	beforeReplace func()
	beforeSave    func()
	beforeFind    func()
	saveFailure   error
}

func (passwords passwords) Replace(ctx context.Context, userID models.ID, current, replacement string) error {
	if passwords.beforeReplace != nil {
		passwords.beforeReplace()
	}
	return passwords.Passwords.Replace(ctx, userID, current, replacement)
}

func (passwords passwords) Find(ctx context.Context, userID models.ID) (string, error) {
	if passwords.beforeFind != nil {
		passwords.beforeFind()
	}
	return passwords.Passwords.Find(ctx, userID)
}

func (passwords passwords) Save(ctx context.Context, userID models.ID, hash string) error {
	if passwords.beforeSave != nil {
		passwords.beforeSave()
	}
	if passwords.saveFailure != nil {
		return passwords.saveFailure
	}
	return passwords.Passwords.Save(ctx, userID, hash)
}

type sessions struct {
	auth.Sessions
	beforeCreate   func()
	invalidateUser func(attempt int) error
	attempts       *int
}

func (sessions sessions) Create(ctx context.Context, session auth.Session) (auth.Session, error) {
	if sessions.beforeCreate != nil {
		sessions.beforeCreate()
	}
	return sessions.Sessions.Create(ctx, session)
}

func (sessions sessions) InvalidateUser(ctx context.Context, userID models.ID) error {
	if sessions.invalidateUser != nil {
		*sessions.attempts++
		if err := sessions.invalidateUser(*sessions.attempts); err != nil {
			return err
		}
	}
	return sessions.Sessions.InvalidateUser(ctx, userID)
}

type interruptedAccounts struct {
	password.Accounts[member]
	isInterrupted *sync.Once
}

func (accounts interruptedAccounts) Delete(ctx context.Context, id models.ID) error {
	if _, err := accounts.FindByID(ctx, id); err != nil {
		return err
	}
	err := accounts.Accounts.Delete(ctx, id)
	accounts.isInterrupted.Do(func() { err = errors.Join(err, context.DeadlineExceeded) })
	return err
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	members := members{newTable[models.ID, member]()}
	return fixture{t: t, members: members, settings: password.Settings{Address: "https://example.com", Cost: cheap}, stores: password.Stores[member]{
		Accounts:    members,
		Passwords:   savedPasswords{newTable[models.ID, string]()},
		ResetTokens: savedTokens{newTable[string, auth.ResetToken]()},
		Sessions:    savedSessions{table: newTable[string, auth.Session]()},
	}}.rebuilt()
}

func (fixture fixture) rebuilt() fixture {
	fixture.t.Helper()
	provider, err := password.New(fixture.stores, fixture.settings)
	if err != nil {
		fixture.t.Fatal(err)
	}
	fixture.Provider = provider
	return fixture
}

func (fixture fixture) signUp() auth.Session {
	fixture.t.Helper()
	cookie, err := fixture.SignUp(fixture.t.Context(), email, first)
	if err != nil {
		fixture.t.Fatal(err)
	}
	return fixture.sessionOf(cookie)
}

func (fixture fixture) sessionOf(cookie auth.Cookie) auth.Session {
	fixture.t.Helper()
	identity, err := fixture.Authenticate(fixture.t.Context(), auth.Credentials{Cookies: map[string]string{auth.SessionCookie: cookie.Value}})
	if err != nil {
		fixture.t.Fatalf("%+v doesn't sign in: %v", cookie, err)
	}
	return identity.Session
}

func (fixture fixture) requestLink() string {
	fixture.t.Helper()
	var link string
	if err := fixture.RequestReset(fixture.t.Context(), email, func(_ context.Context, reset auth.Reset) error {
		link = reset.Link
		return nil
	}); err != nil {
		fixture.t.Fatal(err)
	}
	return link
}

func (fixture fixture) requestToken() string {
	fixture.t.Helper()
	parsed, err := url.Parse(fixture.requestLink())
	if err != nil {
		fixture.t.Fatal(err)
	}
	return parsed.Query().Get("token")
}

func (fixture fixture) expectPassword(right string, wrong ...string) {
	fixture.t.Helper()
	if _, err := fixture.SignIn(fixture.t.Context(), email, right); err != nil {
		fixture.t.Errorf("%q doesn't sign in: %v", right, err)
	}
	for _, attempt := range wrong {
		if cookie, err := fixture.SignIn(fixture.t.Context(), email, attempt); !errors.Is(err, auth.ErrWrongCredentials) || cookie != (auth.Cookie{}) {
			fixture.t.Errorf("%q: got %+v, %v", attempt, cookie, err)
		}
	}
}

func (fixture fixture) expectActive(user models.ID, want int) {
	fixture.t.Helper()
	if active, err := fixture.stores.Sessions.Active(fixture.t.Context(), user); err != nil || len(active) != want {
		fixture.t.Errorf("%d sessions are active, %v, want %d", len(active), err, want)
	}
}

func TestSignUpCreatesAnAccountAndSignsIn(t *testing.T) {
	fixture := newFixture(t)
	cookie, err := fixture.SignUp(t.Context(), " Ada@Example.com ", first)
	if err != nil || !cookie.IsSecure || time.Until(cookie.ExpiresAt) < auth.DefaultLifetime-time.Minute {
		t.Fatalf("got %+v, %v", cookie, err)
	}
	session := fixture.sessionOf(cookie)
	if user, err := fixture.members.FindByID(t.Context(), session.UserID); err != nil || user.Email != email || session.Kind != auth.PageSession {
		t.Errorf("got %+v and %+v, %v", user, session, err)
	}
	for _, taken := range []string{email, "ADA@example.com"} {
		if again, err := fixture.SignUp(t.Context(), taken, second); !errors.Is(err, auth.ErrEmailTaken) || again != (auth.Cookie{}) {
			t.Errorf("%s: got %+v, %v", taken, again, err)
		}
	}
	fixture.expectPassword(first, second)
}

func TestSignUpNamesEveryProblem(t *testing.T) {
	fixture := newFixture(t)
	for attempt, fields := range map[[2]string][]string{
		{"", ""}:                         {"email", "password"},
		{"ada", first}:                   {"email"},
		{"ada@gmail", first}:             {"email"},
		{"ada@localhost", first}:         {"email"},
		{"Ada <ada@example.com>", first}: {"email"},
		{"ada@example.com, grace@example.com", first}:      {"email"},
		{strings.Repeat("a", 250) + "@example.com", first}: {"email"},
		{email, "ñññññññññññ"}:                             {"password"},
		{email, strings.Repeat("a", 257)}:                  {"password"},
	} {
		_, err := fixture.SignUp(t.Context(), attempt[0], attempt[1])
		var got []string
		for _, problem := range auth.FieldErrors(err) {
			got = append(got, problem.Field)
		}
		if strings.Join(got, " ") != strings.Join(fields, " ") {
			t.Errorf("%q: got %v", attempt, err)
		}
	}
	if count := len(fixture.members.values); count != 0 {
		t.Errorf("%d accounts were created", count)
	}
	if _, err := fixture.SignUp(t.Context(), email, "ññññññññññññ"); err != nil {
		t.Errorf("twelve characters: %v", err)
	}
}

func TestAFailedSignUpCanBeRepeated(t *testing.T) {
	fixture := newFixture(t)
	working := fixture.stores.Passwords
	fixture.stores.Passwords = passwords{Passwords: working, saveFailure: errOffline}
	if _, err := fixture.rebuilt().SignUp(t.Context(), email, first); !errors.Is(err, errOffline) {
		t.Errorf("got %v", err)
	}
	fixture.stores.Passwords = working
	fixture.rebuilt().signUp()
}

func TestUndoingASignUpTwiceKeepsItsError(t *testing.T) {
	fixture := newFixture(t)
	fixture.stores.Passwords = passwords{Passwords: fixture.stores.Passwords, saveFailure: errOffline}
	fixture.stores.Accounts = interruptedAccounts{Accounts: fixture.members, isInterrupted: new(sync.Once)}
	if _, err := fixture.rebuilt().SignUp(t.Context(), email, first); !errors.Is(err, errOffline) || errors.Is(err, models.ErrNotFound) {
		t.Errorf("got %v", err)
	}
	if count := len(fixture.members.values); count != 0 {
		t.Errorf("%d accounts are left", count)
	}
}

func TestWrongPasswordsAndUnknownEmailsGetTheSameAnswer(t *testing.T) {
	fixture := newFixture(t)
	fixture.signUp()
	if _, err := fixture.members.Create(t.Context(), "grace@example.com"); err != nil {
		t.Fatal(err)
	}
	for name, attempt := range map[string][2]string{
		"wrong password": {email, second}, "unknown email": {"nobody@example.com", first}, "no password yet": {"grace@example.com", first},
		"malformed email": {"ada", first}, "nothing": {"", ""}, "a very long password": {email, first + strings.Repeat("a", 1<<20)},
	} {
		if cookie, err := fixture.SignIn(t.Context(), attempt[0], attempt[1]); !errors.Is(err, auth.ErrWrongCredentials) || err.Error() != auth.ErrWrongCredentials.Message || cookie != (auth.Cookie{}) {
			t.Errorf("%s: got %+v, %v", name, cookie, err)
		}
	}
}

func TestUnknownEmailsNeedAsMuchHashingAsWrongPasswords(t *testing.T) {
	fixture := newFixture(t)
	fixture.signUp()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, address := range []string{email, "nobody@example.com"} {
		if _, err := fixture.SignIn(ctx, address, second); !errors.Is(err, context.Canceled) {
			t.Errorf("%s was answered without hashing: %v", address, err)
		}
	}
}

func TestEverySignInHasItsOwnSession(t *testing.T) {
	fixture := newFixture(t)
	original := fixture.signUp()
	cookie, err := fixture.SignIn(t.Context(), " ADA@example.com", first)
	if err != nil {
		t.Fatal(err)
	}
	session := fixture.sessionOf(cookie)
	if session.ID == original.ID || session.FamilyID == original.FamilyID {
		t.Error("a sign-in reused a session")
	}
	fixture.expectActive(original.UserID, 2)
}

func TestOnlyActivePageSessionsSignIn(t *testing.T) {
	fixture := newFixture(t)
	session := fixture.signUp()
	create := func(kind auth.Kind, user models.ID, lifetime time.Duration) string {
		created, err := fixture.stores.Sessions.Create(t.Context(), auth.Session{UserID: user, Kind: kind, ExpiresAt: time.Now().Add(lifetime)})
		if err != nil {
			t.Fatal(err)
		}
		return created.ID
	}
	ended := create(auth.PageSession, session.UserID, time.Hour)
	if err := fixture.stores.Sessions.Invalidate(t.Context(), ended); err != nil {
		t.Fatal(err)
	}
	for name, credentials := range map[string]auth.Credentials{
		"nothing":         {},
		"unknown":         {Cookies: map[string]string{"session": "nope"}},
		"other cookie":    {Cookies: map[string]string{"other": session.ID}},
		"bearer":          {Bearer: session.ID},
		"API session":     {Cookies: map[string]string{"session": create(auth.APISession, session.UserID, time.Hour)}},
		"expired session": {Cookies: map[string]string{"session": create(auth.PageSession, session.UserID, -time.Second)}},
		"ended session":   {Cookies: map[string]string{"session": ended}},
		"deleted user":    {Cookies: map[string]string{"session": create(auth.PageSession, "65a0000000000000000000ff", time.Hour)}},
	} {
		if identity, err := fixture.Authenticate(t.Context(), credentials); !errors.Is(err, models.ErrNotFound) || identity != (auth.Identity[member]{}) {
			t.Errorf("%s: got %+v, %v", name, identity, err)
		}
	}
}

func TestSessionsAreExtendedWhileTheyAreUsed(t *testing.T) {
	fixture := newFixture(t)
	user := fixture.signUp().UserID
	for lifetime, isExtended := range map[time.Duration]bool{time.Hour: true, 28 * 24 * time.Hour: true, 29*24*time.Hour + time.Hour: false} {
		created, err := fixture.stores.Sessions.Create(t.Context(), auth.Session{UserID: user, Kind: auth.PageSession, ExpiresAt: time.Now().Add(lifetime)})
		if err != nil {
			t.Fatal(err)
		}
		identity, err := fixture.Authenticate(t.Context(), auth.Credentials{Cookies: map[string]string{"session": created.ID}})
		if err != nil || identity.User.Email != email {
			t.Fatalf("got %+v, %v", identity, err)
		}
		if got := identity.Cookie != (auth.Cookie{}); got != isExtended {
			t.Errorf("%v left: the cookie is %+v", lifetime, identity.Cookie)
		}
		if isExtended && (identity.Cookie.Value != created.ID || identity.Cookie.ExpiresAt != identity.Session.ExpiresAt || time.Until(identity.Session.ExpiresAt) < auth.DefaultLifetime-time.Minute) {
			t.Errorf("%v left: got %+v", lifetime, identity)
		}
	}
}

func TestSignOutEndsOneSession(t *testing.T) {
	fixture := newFixture(t)
	session, other := fixture.signUp(), fixture.sessionOfSignIn()
	for range 2 {
		if cookie, err := fixture.SignOut(t.Context(), session); err != nil || cookie.Value != "" || !cookie.IsSecure {
			t.Errorf("got %+v, %v", cookie, err)
		}
	}
	if found, err := fixture.stores.Sessions.Find(t.Context(), session.ID); err != nil || found.InvalidatedAt.IsZero() {
		t.Errorf("got %+v, %v", found, err)
	}
	fixture.sessionOf(auth.Cookie{Value: other.ID})
}

func (fixture fixture) sessionOfSignIn() auth.Session {
	fixture.t.Helper()
	cookie, err := fixture.SignIn(fixture.t.Context(), email, first)
	if err != nil {
		fixture.t.Fatal(err)
	}
	return fixture.sessionOf(cookie)
}

func TestAResetReplacesThePasswordAndEndsEverySession(t *testing.T) {
	fixture := newFixture(t)
	session := fixture.signUp()
	link, other := fixture.requestLink(), fixture.requestToken()
	if !strings.HasPrefix(link, "https://example.com/reset-password?token=") {
		t.Errorf("got %s", link)
	}
	token := strings.TrimPrefix(link, "https://example.com/reset-password?token=")
	if err := fixture.ResetPassword(t.Context(), token, "short"); len(auth.FieldErrors(err)) != 1 || errors.Is(err, auth.ErrInvalidReset) {
		t.Errorf("a short password: got %v", err)
	}
	if err := fixture.ResetPassword(t.Context(), token, second); err != nil {
		t.Fatal(err)
	}
	fixture.expectActive(session.UserID, 0)
	for name, used := range map[string]string{"used": token, "older": other, "unknown": "nope", "empty": ""} {
		if err := fixture.ResetPassword(t.Context(), used, third); !errors.Is(err, auth.ErrInvalidReset) {
			t.Errorf("the %s link: got %v", name, err)
		}
	}
	fixture.expectPassword(second, first, third)
}

func TestResetsSayNothingAboutUnknownEmails(t *testing.T) {
	fixture := newFixture(t)
	fixture.signUp()
	if err := fixture.RequestReset(t.Context(), "nobody@example.com", func(context.Context, auth.Reset) error {
		t.Error("a link was sent")
		return nil
	}); err != nil {
		t.Errorf("got %v", err)
	}
	if err := fixture.RequestReset(t.Context(), "nobody", nil); !errors.Is(err, auth.ErrInvalidEmail) {
		t.Errorf("a malformed email: got %v", err)
	}
	if err := fixture.RequestReset(t.Context(), email, func(context.Context, auth.Reset) error { return errOffline }); !errors.Is(err, errOffline) {
		t.Errorf("a failed delivery: got %v", err)
	}
}

func TestAnAccountWithoutAPasswordCanChooseOne(t *testing.T) {
	fixture := newFixture(t)
	if _, err := fixture.members.Create(t.Context(), email); err != nil {
		t.Fatal(err)
	}
	if err := fixture.ResetPassword(t.Context(), fixture.requestToken(), first); err != nil {
		t.Fatal(err)
	}
	fixture.expectPassword(first, second)
}

func TestALinkStopsWorkingWhenTheEmailChanges(t *testing.T) {
	fixture := newFixture(t)
	session := fixture.signUp()
	token := fixture.requestToken()
	user, err := fixture.members.FindByID(t.Context(), session.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.members.ChangeEmail(t.Context(), user, "new@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := fixture.ResetPassword(t.Context(), token, second); !errors.Is(err, auth.ErrInvalidReset) {
		t.Errorf("got %v", err)
	}
	if _, err := fixture.SignIn(t.Context(), "new@example.com", first); err != nil {
		t.Errorf("the password changed: %v", err)
	}
}

func TestLinksExpire(t *testing.T) {
	fixture := newFixture(t)
	fixture.signUp()
	fixture.settings.ResetLifetime = time.Millisecond
	token := fixture.rebuilt().requestToken()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	<-ctx.Done()
	if err := fixture.ResetPassword(t.Context(), token, second); !errors.Is(err, auth.ErrInvalidReset) {
		t.Errorf("got %v", err)
	}
}

func TestChangingThePasswordKeepsOnlyThisBrowser(t *testing.T) {
	fixture := newFixture(t)
	session := fixture.signUp()
	fixture.sessionOfSignIn()
	token := fixture.requestToken()
	for current, replacement := range map[string]string{second: third, first: "short"} {
		if cookie, err := fixture.ChangePassword(t.Context(), session, current, replacement); len(auth.FieldErrors(err)) != 1 || cookie != (auth.Cookie{}) {
			t.Errorf("%q to %q: got %+v, %v", current, replacement, cookie, err)
		}
	}
	fixture.expectActive(session.UserID, 2)
	cookie, err := fixture.ChangePassword(t.Context(), session, first, second)
	if err != nil {
		t.Fatal(err)
	}
	if renewed := fixture.sessionOf(cookie); renewed.ID == session.ID || renewed.UserID != session.UserID {
		t.Errorf("got %+v", renewed)
	}
	fixture.expectActive(session.UserID, 1)
	if err := fixture.ResetPassword(t.Context(), token, third); !errors.Is(err, auth.ErrInvalidReset) {
		t.Errorf("an older link: got %v", err)
	}
	fixture.expectPassword(second, first)
}

func TestChangingTheEmailKeepsOnlyThisBrowser(t *testing.T) {
	fixture := newFixture(t)
	session := fixture.signUp()
	if _, err := fixture.SignUp(t.Context(), "grace@example.com", first); err != nil {
		t.Fatal(err)
	}
	other := fixture.sessionOfSignIn()
	for attempt, want := range map[[2]string]error{
		{second, "new@example.com"}: auth.ErrWrongPassword, {first, "new"}: auth.ErrInvalidEmail, {first, "new@gmail"}: auth.ErrInvalidEmail, {first, "Grace@example.com"}: auth.ErrEmailTaken,
	} {
		if _, err := fixture.ChangeEmail(t.Context(), session, attempt[0], attempt[1]); !errors.Is(err, want) {
			t.Errorf("%q: got %v", attempt, err)
		}
	}
	fixture.sessionOf(auth.Cookie{Value: session.ID})
	fixture.sessionOf(auth.Cookie{Value: other.ID})
	cookie, err := fixture.ChangeEmail(t.Context(), session, first, "New@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if renewed := fixture.sessionOf(cookie); renewed.ID == session.ID {
		t.Error("the session ID stayed the same")
	}
	fixture.expectActive(session.UserID, 1)
	if _, err := fixture.SignIn(t.Context(), "new@example.com", first); err != nil {
		t.Error(err)
	}
	if _, err := fixture.SignIn(t.Context(), email, first); !errors.Is(err, auth.ErrWrongCredentials) {
		t.Errorf("the old email: got %v", err)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	for address, isSecure := range map[string]bool{
		"https://example.com": true, "https://example.com/": true, "http://localhost:3000": false, "http://shop.localhost": false, "http://127.0.0.1:3000": false, "http://[::1]:3000": false,
	} {
		fixture := newFixture(t)
		fixture.settings.Address = address
		fixture = fixture.rebuilt()
		if cookie, err := fixture.SignUp(t.Context(), email, first); err != nil || cookie.IsSecure != isSecure {
			t.Errorf("%s: got %+v, %v", address, cookie, err)
		}
		if link := fixture.requestLink(); !strings.HasPrefix(link, strings.TrimSuffix(address, "/")+"/reset-password?") {
			t.Errorf("%s: got %s", address, link)
		}
	}
	for _, settings := range []password.Settings{
		{}, {Address: "example.com"}, {Address: "http://example.com"}, {Address: "http://localhost.example.com"}, {Address: "ftp://localhost"},
		{Address: "https://ada:secret@example.com"}, {Address: "https://example.com?a=1"}, {Address: "https://"},
		{Address: "https://example.com", SessionLifetime: -1}, {Address: "https://example.com", ResetLifetime: -1},
		{Address: "https://example.com", ResetPath: "reset"}, {Address: "https://example.com", ResetPath: "//elsewhere.example"},
		{Address: "https://example.com", ResetPath: "/reset?a=1"}, {Address: "https://example.com", ResetPath: "/reset#top"},
		{Address: "https://example.com", MinimumLength: 300}, {Address: "https://example.com", Cost: password.Cost{Passes: 1}},
	} {
		if _, err := password.New(password.Stores[member]{}, settings); !errors.Is(err, password.ErrInvalidSettings) {
			t.Errorf("%+v: got %v", settings, err)
		}
	}
}
