package storetest

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func RunSessions(t *testing.T, open OpenSessions) {
	t.Run("sessions round trip", func(t *testing.T) { checkSessionRoundTrip(t, open(t, auth.Settings{})) })
	t.Run("invalid sessions are refused", func(t *testing.T) { checkInvalidSessions(t, open(t, auth.Settings{})) })
	t.Run("a session is invalidated once", func(t *testing.T) { checkInvalidation(t, open(t, auth.Settings{})) })
	t.Run("expired sessions", func(t *testing.T) { checkExpiredSessions(t, open(t, auth.Settings{})) })
	t.Run("extending", func(t *testing.T) { checkExtending(t, open(t, auth.Settings{})) })
	t.Run("rotating", func(t *testing.T) { checkRotating(t, open(t, auth.Settings{})) })
	t.Run("simultaneous rotations", func(t *testing.T) { checkSimultaneousRotations(t, open(t, auth.Settings{})) })
	t.Run("a used refresh token repeats its answer for a moment", func(t *testing.T) { checkGraceWindow(t, open(t, auth.Settings{GraceWindow: time.Minute})) })
	t.Run("a refresh token used again later ends its family", func(t *testing.T) { checkReuse(t, open(t, auth.Settings{GraceWindow: time.Nanosecond})) })
	t.Run("a revoked family stays revoked", func(t *testing.T) { checkRevokedWhileRotating(t, open(t, auth.Settings{})) })
	t.Run("families", func(t *testing.T) { checkFamilies(t, open(t, auth.Settings{})) })
	t.Run("users", func(t *testing.T) { checkUsers(t, open(t, auth.Settings{})) })
	t.Run("canceled session requests", func(t *testing.T) { checkSessionCancellation(t, open(t, auth.Settings{})) })
}

func checkSessionRoundTrip(t *testing.T, sessions auth.Sessions) {
	before := time.Now().Add(-time.Millisecond)
	expiresAt := time.Now().Add(time.Hour)
	created := signIn(t, sessions, auth.Session{UserID: ada, Kind: auth.PageSession, ExpiresAt: expiresAt})
	if len(created.ID) < minimumIDLength || len(created.FamilyID) < minimumIDLength || created.ID == created.FamilyID {
		t.Errorf("weak or repeated IDs: %+v", created)
	}
	if created.UserID != ada || created.Kind != auth.PageSession || !created.InvalidatedAt.IsZero() || created.ExpiresAt.Sub(expiresAt).Abs() > time.Millisecond {
		t.Errorf("got %+v", created)
	}
	if created.CreatedAt.Before(before) || created.CreatedAt.After(time.Now()) {
		t.Errorf("created at %v", created.CreatedAt)
	}
	if created.RefreshToken != "" {
		t.Error("a page session has a refresh token")
	}
	expectSession(t, sessions, created)
	chosen := signIn(t, sessions, auth.Session{ID: "chosen", FamilyID: "clerk", UserID: ada, Kind: auth.APISession, ExpiresAt: expiresAt, InvalidatedAt: expiresAt, CreatedAt: expiresAt})
	if chosen.ID == "chosen" || chosen.FamilyID != "clerk" || !chosen.InvalidatedAt.IsZero() || chosen.CreatedAt.After(time.Now()) {
		t.Errorf("a session chose its own ID or timestamps: %+v", chosen)
	}
	if other := signIn(t, sessions, auth.Session{UserID: ada, Kind: auth.PageSession, ExpiresAt: expiresAt}); other.ID == created.ID || other.FamilyID == created.FamilyID {
		t.Error("two sessions share an ID")
	}
	for _, id := range []string{"", "nope", created.FamilyID, "chosen"} {
		if found, err := sessions.Find(t.Context(), id); !errors.Is(err, data.ErrNotFound) || found != (auth.Session{}) {
			t.Errorf("%q: got %+v, %v", id, found, err)
		}
	}
}

func checkInvalidSessions(t *testing.T, sessions auth.Sessions) {
	valid := auth.Session{UserID: ada, Kind: auth.PageSession, ExpiresAt: time.Now().Add(time.Hour)}
	for name, spoil := range map[string]func(session *auth.Session){
		"no user":        func(session *auth.Session) { session.UserID = "" },
		"malformed user": func(session *auth.Session) { session.UserID = "ada" },
		"no kind":        func(session *auth.Session) { session.Kind = "" },
		"unknown kind":   func(session *auth.Session) { session.Kind = "other" },
		"no expiry":      func(session *auth.Session) { session.ExpiresAt = time.Time{} },
		"outlives the retention": func(session *auth.Session) {
			session.ExpiresAt = time.Now().Add(auth.DefaultLifetime + time.Hour)
		},
	} {
		session := valid
		spoil(&session)
		if created, err := sessions.Create(t.Context(), session); !errors.Is(err, auth.ErrInvalidSession) || created != (auth.Session{}) {
			t.Errorf("%s: got %+v, %v", name, created, err)
		}
	}
	created, token := signIn(t, sessions, valid), signInWithToken(t, sessions).RefreshToken
	for name, expiresAt := range map[string]time.Time{"no expiry": {}, "too long": time.Now().Add(auth.DefaultLifetime + time.Hour)} {
		if _, err := sessions.Extend(t.Context(), created.ID, expiresAt); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("extend with %s: %v", name, err)
		}
		if _, err := sessions.Rotate(t.Context(), token, expiresAt); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("rotate with %s: %v", name, err)
		}
	}
	expectSession(t, sessions, created)
	if err := sessions.InvalidateFamily(t.Context(), ""); !errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("no family: %v", err)
	}
	for _, id := range []data.ID{"", "ada"} {
		if err := sessions.InvalidateUser(t.Context(), id); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("invalidate user %q: %v", id, err)
		}
		if _, err := sessions.Active(t.Context(), id); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("sessions of user %q: %v", id, err)
		}
	}
}

func checkInvalidation(t *testing.T, sessions auth.Sessions) {
	created, other := signInAs(t, sessions, ada), signInAs(t, sessions, ada)
	succeeded := simultaneously(func() error { return sessions.Invalidate(t.Context(), created.ID) })
	if succeeded != 1 {
		t.Errorf("%d of %d simultaneous requests invalidated the session", succeeded, simultaneous)
	}
	found, err := sessions.Find(t.Context(), created.ID)
	if err != nil || found.IsActive(time.Now()) || found.InvalidatedAt.Before(created.CreatedAt) || found.InvalidatedAt.After(time.Now()) {
		t.Errorf("got %+v, %v", found, err)
	}
	for _, id := range []string{created.ID, "nope", ""} {
		if err := sessions.Invalidate(t.Context(), id); !errors.Is(err, data.ErrNotFound) {
			t.Errorf("%q: got %v", id, err)
		}
	}
	expectSession(t, sessions, other)
}

func checkExpiredSessions(t *testing.T, sessions auth.Sessions) {
	expired := signIn(t, sessions, auth.Session{UserID: ada, Kind: auth.APISession, ExpiresAt: time.Now().Add(-time.Second)})
	if err := sessions.Invalidate(t.Context(), expired.ID); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("invalidate: %v", err)
	}
	if _, err := sessions.Extend(t.Context(), expired.ID, time.Now().Add(time.Hour)); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("extend: %v", err)
	}
	if _, err := sessions.Rotate(t.Context(), expired.RefreshToken, time.Now().Add(time.Hour)); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("rotate: %v", err)
	}
	expectActive(t, sessions, ada)
}

func checkExtending(t *testing.T, sessions auth.Sessions) {
	created := signInAs(t, sessions, ada)
	later := time.Now().Add(2 * time.Hour)
	extended, err := sessions.Extend(t.Context(), created.ID, later)
	if err != nil || extended.ExpiresAt.Sub(later).Abs() > time.Millisecond {
		t.Fatalf("got %+v, %v", extended, err)
	}
	created.ExpiresAt = extended.ExpiresAt
	if extended != created {
		t.Errorf("extending changed more than the expiry: %+v", extended)
	}
	if kept, err := sessions.Extend(t.Context(), created.ID, time.Now().Add(time.Minute)); err != nil || kept != extended {
		t.Errorf("a late request shortened the session: %+v, %v", kept, err)
	}
	expectSession(t, sessions, extended)
	if err := sessions.Invalidate(t.Context(), created.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{created.ID, "nope"} {
		if _, err := sessions.Extend(t.Context(), id, later); !errors.Is(err, data.ErrNotFound) {
			t.Errorf("%q came back: %v", id, err)
		}
	}
}

func checkRotating(t *testing.T, sessions auth.Sessions) {
	first := signInWithToken(t, sessions)
	later := time.Now().Add(2 * time.Hour)
	second, err := sessions.Rotate(t.Context(), first.RefreshToken, later)
	if err != nil || second.ID == first.ID || second.FamilyID != first.FamilyID || second.UserID != ada || second.Kind != auth.APISession || second.ExpiresAt.Sub(later).Abs() > time.Millisecond {
		t.Fatalf("got %+v, %v", second, err)
	}
	if second.RefreshToken == "" || second.RefreshToken == first.RefreshToken {
		t.Errorf("the refresh token %q became %q", first.RefreshToken, second.RefreshToken)
	}
	expectSession(t, sessions, second)
	expectActive(t, sessions, ada, second)
	if replaced, err := sessions.Find(t.Context(), first.ID); err != nil || replaced.InvalidatedAt.IsZero() {
		t.Errorf("the replaced session: %+v, %v", replaced, err)
	}
	page := signInAs(t, sessions, grace)
	_, secret, _ := strings.Cut(first.RefreshToken, ".")
	for _, token := range []string{"", "nope", ".", second.ID, second.ID + ".", second.ID + "." + secret, "nope." + secret, page.ID, page.ID + "."} {
		if again, err := sessions.Rotate(t.Context(), token, later); !errors.Is(err, data.ErrNotFound) || again != (auth.Session{}) {
			t.Errorf("%q: got %+v, %v", token, again, err)
		}
	}
	expectActive(t, sessions, ada, second)
	expectActive(t, sessions, grace, page)
}

func checkSimultaneousRotations(t *testing.T, sessions auth.Sessions) {
	created := signInWithToken(t, sessions)
	answers := make(chan auth.Session, simultaneous)
	succeeded := simultaneously(func() error {
		answer, err := sessions.Rotate(t.Context(), created.RefreshToken, time.Now().Add(time.Hour))
		answers <- answer
		return err
	})
	first := <-answers
	for range simultaneous - 1 {
		if answer := <-answers; answer != first || answer.RefreshToken == "" {
			t.Errorf("got  %+v\nwant %+v", answer, first)
		}
	}
	if succeeded != simultaneous {
		t.Errorf("%d of %d refreshes succeeded", succeeded, simultaneous)
	}
	expectActive(t, sessions, ada, first)
}

func checkGraceWindow(t *testing.T, sessions auth.Sessions) {
	first := signInWithToken(t, sessions)
	second := rotate(t, sessions, first)
	if repeated := rotate(t, sessions, first); repeated != second {
		t.Errorf("got  %+v\nwant %+v", repeated, second)
	}
	third := rotate(t, sessions, second)
	if latest := rotate(t, sessions, first); latest != third {
		t.Errorf("got  %+v\nwant %+v", latest, third)
	}
	expectActive(t, sessions, ada, third)
	other := signInWithToken(t, sessions)
	if err := sessions.Invalidate(t.Context(), third.ID); err != nil {
		t.Fatal(err)
	}
	for _, signedOut := range []auth.Session{first, second, third} {
		if again, err := sessions.Rotate(t.Context(), signedOut.RefreshToken, time.Now().Add(time.Hour)); !errors.Is(err, data.ErrNotFound) || again != (auth.Session{}) {
			t.Errorf("after signing out: got %+v, %v", again, err)
		}
	}
	expectActive(t, sessions, ada, other)
}

func checkReuse(t *testing.T, sessions auth.Sessions) {
	first, other := signInWithToken(t, sessions), signInWithToken(t, sessions)
	second := rotate(t, sessions, first)
	for replacedAt := time.Now(); time.Since(replacedAt) < 2*time.Millisecond; {
		runtime.Gosched()
	}
	expectActive(t, sessions, ada, second, other)
	if again, err := sessions.Rotate(t.Context(), first.RefreshToken, time.Now().Add(time.Hour)); !errors.Is(err, auth.ErrReusedToken) || again != (auth.Session{}) {
		t.Errorf("got %+v, %v", again, err)
	}
	expectActive(t, sessions, ada, other)
	if _, err := sessions.Rotate(t.Context(), second.RefreshToken, time.Now().Add(time.Hour)); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("the replacement still works: %v", err)
	}
}

func checkRevokedWhileRotating(t *testing.T, sessions auth.Sessions) {
	for range revocationRounds {
		created := signInWithToken(t, sessions)
		var group sync.WaitGroup
		group.Go(func() {
			if _, err := sessions.Rotate(t.Context(), created.RefreshToken, time.Now().Add(time.Hour)); err != nil && !errors.Is(err, data.ErrNotFound) {
				t.Errorf("rotate: %v", err)
			}
		})
		group.Go(func() {
			if err := sessions.InvalidateFamily(t.Context(), created.FamilyID); err != nil {
				t.Errorf("revoke: %v", err)
			}
		})
		group.Wait()
		expectActive(t, sessions, ada)
	}
}

func checkFamilies(t *testing.T, sessions auth.Sessions) {
	first := signInAs(t, sessions, ada)
	second := signIn(t, sessions, auth.Session{FamilyID: first.FamilyID, UserID: ada, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)})
	other := signInAs(t, sessions, ada)
	if err := sessions.Invalidate(t.Context(), first.ID); err != nil {
		t.Fatal(err)
	}
	before, err := sessions.Find(t.Context(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := sessions.InvalidateFamily(t.Context(), first.FamilyID); err != nil {
			t.Fatal(err)
		}
	}
	expectSession(t, sessions, before)
	if found, err := sessions.Find(t.Context(), second.ID); err != nil || found.InvalidatedAt.IsZero() {
		t.Errorf("got %+v, %v", found, err)
	}
	expectActive(t, sessions, ada, other)
	if err := sessions.InvalidateFamily(t.Context(), "nope"); err != nil {
		t.Errorf("an unknown family: %v", err)
	}
}

func checkUsers(t *testing.T, sessions auth.Sessions) {
	first := signInAs(t, sessions, ada)
	for time.Since(first.CreatedAt) < 2*time.Millisecond {
		runtime.Gosched()
	}
	second, other := signInAs(t, sessions, ada), signInAs(t, sessions, grace)
	expectActive(t, sessions, ada, first, second)
	for range 2 {
		if err := sessions.InvalidateUser(t.Context(), ada); err != nil {
			t.Fatal(err)
		}
	}
	expectActive(t, sessions, ada)
	expectActive(t, sessions, grace, other)
	next := signInAs(t, sessions, ada)
	expectActive(t, sessions, ada, next)
}

func checkSessionCancellation(t *testing.T, sessions auth.Sessions) {
	created := signInAs(t, sessions, ada)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	later := time.Now().Add(time.Hour)
	for name, call := range map[string]func() error{
		"create":            func() error { _, err := sessions.Create(ctx, created); return err },
		"find":              func() error { _, err := sessions.Find(ctx, created.ID); return err },
		"extend":            func() error { _, err := sessions.Extend(ctx, created.ID, later); return err },
		"rotate":            func() error { _, err := sessions.Rotate(ctx, created.RefreshToken, later); return err },
		"invalidate":        func() error { return sessions.Invalidate(ctx, created.ID) },
		"invalidate family": func() error { return sessions.InvalidateFamily(ctx, created.FamilyID) },
		"invalidate user":   func() error { return sessions.InvalidateUser(ctx, ada) },
		"active":            func() error { _, err := sessions.Active(ctx, ada); return err },
	} {
		if err := call(); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	expectSession(t, sessions, created)
	expectActive(t, sessions, ada, created)
}

func signInAs(t *testing.T, sessions auth.Sessions, user data.ID) auth.Session {
	t.Helper()
	return signIn(t, sessions, auth.Session{UserID: user, Kind: auth.PageSession, ExpiresAt: time.Now().Add(time.Hour)})
}

func signInWithToken(t *testing.T, sessions auth.Sessions) auth.Session {
	t.Helper()
	return signIn(t, sessions, auth.Session{UserID: ada, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)})
}

func rotate(t *testing.T, sessions auth.Sessions, session auth.Session) auth.Session {
	t.Helper()
	replacement, err := sessions.Rotate(t.Context(), session.RefreshToken, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return replacement
}

func signIn(t *testing.T, sessions auth.Sessions, session auth.Session) auth.Session {
	t.Helper()
	created, err := sessions.Create(t.Context(), session)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func simultaneously(call func() error) int {
	results := make(chan error, simultaneous)
	for range simultaneous {
		go func() { results <- call() }()
	}
	succeeded := 0
	for range simultaneous {
		if err := <-results; err == nil {
			succeeded++
		}
	}
	return succeeded
}

func expectSession(t *testing.T, sessions auth.Sessions, want auth.Session) {
	t.Helper()
	want.RefreshToken = ""
	if found, err := sessions.Find(t.Context(), want.ID); err != nil || found != want {
		t.Errorf("got  %+v, %v\nwant %+v", found, err, want)
	}
}

func expectActive(t *testing.T, sessions auth.Sessions, user data.ID, want ...auth.Session) {
	t.Helper()
	active, err := sessions.Active(t.Context(), user)
	if err != nil {
		t.Error(err)
		return
	}
	families := map[string]auth.Session{}
	for index, session := range active {
		if index > 0 && session.CreatedAt.After(active[index-1].CreatedAt) {
			t.Error("the newest session is not first")
		}
		families[session.FamilyID] = session
	}
	if len(active) != len(want) {
		t.Errorf("got %d active sessions, want %d", len(active), len(want))
	}
	for _, session := range want {
		session.ID, session.RefreshToken = "", ""
		if families[session.FamilyID] != session {
			t.Errorf("got  %+v\nwant %+v", families[session.FamilyID], session)
		}
	}
}
