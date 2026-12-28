package storetest

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func RunSessions(t *testing.T, open OpenSessions) {
	t.Run("sessions round trip", func(t *testing.T) { checkSessionRoundTrip(t, open(t)) })
	t.Run("invalid sessions are refused", func(t *testing.T) { checkInvalidSessions(t, open(t)) })
	t.Run("a session is invalidated once", func(t *testing.T) { checkInvalidation(t, open(t)) })
	t.Run("expired sessions", func(t *testing.T) { checkExpiredSessions(t, open(t)) })
	t.Run("extending", func(t *testing.T) { checkExtending(t, open(t)) })
	t.Run("rotating", func(t *testing.T) { checkRotating(t, open(t)) })
	t.Run("simultaneous rotations", func(t *testing.T) { checkSimultaneousRotations(t, open(t)) })
	t.Run("a revoked family stays revoked", func(t *testing.T) { checkRevokedWhileRotating(t, open(t)) })
	t.Run("families", func(t *testing.T) { checkFamilies(t, open(t)) })
	t.Run("users", func(t *testing.T) { checkUsers(t, open(t)) })
	t.Run("canceled session requests", func(t *testing.T) { checkSessionCancellation(t, open(t)) })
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
	created := signIn(t, sessions, valid)
	for name, expiresAt := range map[string]time.Time{"no expiry": {}, "too long": time.Now().Add(auth.DefaultLifetime + time.Hour)} {
		if _, err := sessions.Extend(t.Context(), created.ID, expiresAt); !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("extend with %s: %v", name, err)
		}
		if _, err := sessions.Rotate(t.Context(), created.ID, expiresAt); !errors.Is(err, auth.ErrInvalidSession) {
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
	if _, err := sessions.Rotate(t.Context(), expired.ID, time.Now().Add(time.Hour)); !errors.Is(err, data.ErrNotFound) {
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
	first := signIn(t, sessions, auth.Session{UserID: ada, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)})
	later := time.Now().Add(2 * time.Hour)
	second, err := sessions.Rotate(t.Context(), first.ID, later)
	if err != nil || second.ID == first.ID || second.FamilyID != first.FamilyID || second.UserID != ada || second.Kind != auth.APISession || second.ExpiresAt.Sub(later).Abs() > time.Millisecond {
		t.Fatalf("got %+v, %v", second, err)
	}
	expectSession(t, sessions, second)
	expectActive(t, sessions, ada, second)
	if replaced, err := sessions.Find(t.Context(), first.ID); err != nil || replaced.InvalidatedAt.IsZero() {
		t.Errorf("the replaced session: %+v, %v", replaced, err)
	}
	for _, id := range []string{first.ID, "nope"} {
		if again, err := sessions.Rotate(t.Context(), id, later); !errors.Is(err, data.ErrNotFound) || again != (auth.Session{}) {
			t.Errorf("%q: got %+v, %v", id, again, err)
		}
	}
	expectActive(t, sessions, ada, second)
}

func checkSimultaneousRotations(t *testing.T, sessions auth.Sessions) {
	created := signInAs(t, sessions, ada)
	succeeded := simultaneously(func() error {
		_, err := sessions.Rotate(t.Context(), created.ID, time.Now().Add(time.Hour))
		return err
	})
	active, err := sessions.Active(t.Context(), ada)
	if err != nil || succeeded != 1 || len(active) != 1 {
		t.Errorf("%d rotations succeeded and left %d sessions, %v", succeeded, len(active), err)
	}
}

func checkRevokedWhileRotating(t *testing.T, sessions auth.Sessions) {
	for range revocationRounds {
		created := signInAs(t, sessions, ada)
		var group sync.WaitGroup
		group.Go(func() {
			if _, err := sessions.Rotate(t.Context(), created.ID, time.Now().Add(time.Hour)); err != nil && !errors.Is(err, data.ErrNotFound) {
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
		"rotate":            func() error { _, err := sessions.Rotate(ctx, created.ID, later); return err },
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
		session.ID = ""
		if families[session.FamilyID] != session {
			t.Errorf("got  %+v\nwant %+v", families[session.FamilyID], session)
		}
	}
}
