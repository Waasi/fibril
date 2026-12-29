package password_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password"
)

func (fixture fixture) resetTo(replacement string) func() {
	var once sync.Once
	token := fixture.requestToken()
	return func() {
		once.Do(func() {
			if err := fixture.ResetPassword(fixture.t.Context(), token, replacement); err != nil {
				fixture.t.Error(err)
			}
		})
	}
}

func (fixture fixture) interruptedBeforeReplacing(act func()) fixture {
	fixture.stores.Passwords = passwords{Passwords: fixture.stores.Passwords, beforeReplace: act}
	return fixture.rebuilt()
}

func (fixture fixture) interruptedBeforeCreatingASession(act func()) fixture {
	fixture.stores.Sessions = sessions{Sessions: fixture.stores.Sessions, beforeCreate: act}
	return fixture.rebuilt()
}

func TestAnOldPasswordNeverComesBackAfterAReset(t *testing.T) {
	for name, act := range map[string]func(fixture fixture, session auth.Session, reset func()) error{
		"signing in": func(fixture fixture, _ auth.Session, reset func()) error {
			_, err := fixture.interruptedBeforeCreatingASession(reset).SignIn(t.Context(), email, first)
			return err
		},
		"rehashing": func(fixture fixture, _ auth.Session, reset func()) error {
			fixture.settings.Cost = password.Cost{Memory: 128, Passes: 1, Threads: 1}
			_, err := fixture.interruptedBeforeReplacing(reset).SignIn(t.Context(), email, first)
			return err
		},
		"changing the password": func(fixture fixture, session auth.Session, reset func()) error {
			_, err := fixture.interruptedBeforeReplacing(reset).ChangePassword(t.Context(), session, first, second)
			return err
		},
		"having changed the password": func(fixture fixture, session auth.Session, reset func()) error {
			_, err := fixture.interruptedBeforeCreatingASession(reset).ChangePassword(t.Context(), session, first, second)
			return err
		},
		"having changed the email": func(fixture fixture, session auth.Session, reset func()) error {
			_, err := fixture.interruptedBeforeCreatingASession(reset).ChangeEmail(t.Context(), session, first, "new@example.com")
			return err
		},
		"having sent the same email": func(fixture fixture, session auth.Session, reset func()) error {
			_, err := fixture.interruptedBeforeCreatingASession(reset).ChangeEmail(t.Context(), session, first, email)
			if err != nil && err.Error() != auth.ErrWrongPassword.Error() {
				t.Errorf("undoing nothing failed: %v", err)
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newFixture(t)
			session := fixture.signUp()
			reset := fixture.resetTo(third)
			if strings.HasPrefix(name, "having") {
				reset = func() {
					hash, err := newHasher(t, cheap).Hash(t.Context(), third)
					if err != nil {
						t.Fatal(err)
					}
					if err := errors.Join(fixture.stores.Passwords.Save(t.Context(), session.UserID, hash), fixture.stores.Sessions.InvalidateUser(t.Context(), session.UserID)); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := act(fixture, session, reset); !errors.Is(err, auth.ErrWrongCredentials) && !errors.Is(err, auth.ErrWrongPassword) {
				t.Errorf("got %v", err)
			}
			fixture.expectActive(session.UserID, 0)
			fixture.expectPassword(third, first, second)
		})
	}
}

func TestAnOldPasswordCannotChangeTheEmailAfterAReset(t *testing.T) {
	fixture := newFixture(t)
	session := fixture.signUp()
	reset, finds := fixture.resetTo(third), 0
	fixture.stores.Passwords = passwords{Passwords: fixture.stores.Passwords, beforeFind: func() {
		if finds++; finds == 2 {
			reset()
		}
	}}
	if _, err := fixture.rebuilt().ChangeEmail(t.Context(), session, first, "new@example.com"); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("got %v", err)
	}
	fixture.expectPassword(third, first)
}

func TestSimultaneousSignInsMayAllImproveTheHash(t *testing.T) {
	fixture := newFixture(t)
	fixture.signUp()
	fixture.settings.Cost = password.Cost{Memory: 128, Passes: 1, Threads: 1}
	fixture = fixture.rebuilt()
	var requests sync.WaitGroup
	for range 10 {
		requests.Go(func() {
			if _, err := fixture.SignIn(t.Context(), email, first); err != nil {
				t.Error(err)
			}
		})
	}
	requests.Wait()
	user, err := fixture.stores.Accounts.FindByEmail(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	if hash, err := fixture.stores.Passwords.Find(t.Context(), user.ID); err != nil || newHasher(t, fixture.settings.Cost).IsOutdated(hash) {
		t.Errorf("the hash was not improved: %s, %v", hash, err)
	}
}

func TestSessionsEndEvenIfTheStoreFailsForAMoment(t *testing.T) {
	for name, test := range map[string]struct {
		failing map[int]bool
		isReset bool
	}{
		"before anything changed": {map[int]bool{1: true}, false},
		"afterwards, twice":       {map[int]bool{2: true, 3: true}, true},
	} {
		fixture := newFixture(t)
		session, attempts := fixture.signUp(), 0
		token := fixture.requestToken()
		fixture.stores.Sessions = sessions{Sessions: fixture.stores.Sessions, attempts: &attempts, invalidateUser: func(attempt int) error {
			if test.failing[attempt] {
				return errOffline
			}
			return nil
		}}
		fixture = fixture.rebuilt()
		err := fixture.ResetPassword(t.Context(), token, second)
		if (err == nil) != test.isReset {
			t.Errorf("%s: got %v", name, err)
		}
		if test.isReset {
			fixture.expectActive(session.UserID, 0)
			fixture.expectPassword(second, first)
		} else {
			fixture.expectPassword(first, second)
		}
	}
}

func TestAnEmailChangeCanBeFinishedAfterTheStoreFailed(t *testing.T) {
	fixture := newFixture(t)
	session, attempts := fixture.signUp(), 0
	fixture.sessionOfSignIn()
	fixture.stores.Sessions = sessions{Sessions: fixture.stores.Sessions, attempts: &attempts, invalidateUser: func(attempt int) error {
		if attempt <= 3 {
			return errOffline
		}
		return nil
	}}
	fixture = fixture.rebuilt()
	if _, err := fixture.ChangeEmail(t.Context(), session, first, "new@example.com"); !errors.Is(err, errOffline) {
		t.Fatalf("got %v", err)
	}
	fixture.expectActive(session.UserID, 2)
	cookie, err := fixture.ChangeEmail(t.Context(), session, first, "New@example.com")
	if err != nil || cookie.Value == session.ID {
		t.Errorf("a second try: got %+v, %v", cookie, err)
	}
	fixture.expectActive(session.UserID, 1)
	if renewed := fixture.sessionOf(cookie); renewed.UserID != session.UserID {
		t.Errorf("got %+v", renewed)
	}
}

func TestASignInDuringAResetIsEndedToo(t *testing.T) {
	fixture := newFixture(t)
	session, token := fixture.signUp(), fixture.requestToken()
	original := fixture
	fixture.stores.Passwords = passwords{Passwords: fixture.stores.Passwords, beforeSave: func() { original.sessionOfSignIn() }}
	if err := fixture.rebuilt().ResetPassword(t.Context(), token, second); err != nil {
		t.Fatal(err)
	}
	fixture.expectActive(session.UserID, 0)
}

func TestAnEmailTakenMeanwhileEndsNoSession(t *testing.T) {
	fixture := newFixture(t)
	session, finds := fixture.signUp(), 0
	fixture.stores.Passwords = passwords{Passwords: fixture.stores.Passwords, beforeFind: func() {
		if finds++; finds == 2 {
			if _, err := fixture.members.Create(t.Context(), "new@example.com"); err != nil {
				t.Error(err)
			}
		}
	}}
	if _, err := fixture.rebuilt().ChangeEmail(t.Context(), session, first, "new@example.com"); !errors.Is(err, auth.ErrEmailTaken) {
		t.Errorf("got %v", err)
	}
	fixture.expectActive(session.UserID, 1)
}
