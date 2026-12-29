package storetest

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func RunPasswords(t *testing.T, open OpenPasswords) {
	t.Run("passwords are saved and replaced", func(t *testing.T) { checkPasswords(t, open(t)) })
	t.Run("only one of several replacements wins", func(t *testing.T) { checkSimultaneousReplacements(t, open(t)) })
	t.Run("canceled password requests", func(t *testing.T) { checkPasswordCancellation(t, open(t)) })
}

func RunResetTokens(t *testing.T, open OpenResetTokens) {
	t.Run("a reset token works once", func(t *testing.T) { checkResetToken(t, open(t)) })
	t.Run("simultaneous uses of a reset token", func(t *testing.T) { checkSimultaneousResets(t, open(t)) })
	t.Run("expired and invalid reset tokens", func(t *testing.T) { checkInvalidResets(t, open(t)) })
	t.Run("the reset tokens of a user are deleted", func(t *testing.T) { checkDeletedResets(t, open(t)) })
	t.Run("canceled reset requests", func(t *testing.T) { checkResetCancellation(t, open(t)) })
}

func checkPasswords(t *testing.T, passwords auth.Passwords) {
	if hash, err := passwords.Find(t.Context(), ada); !errors.Is(err, data.ErrNotFound) || hash != "" {
		t.Errorf("no password yet: got %q, %v", hash, err)
	}
	for _, current := range []string{"", "one"} {
		if err := passwords.Replace(t.Context(), ada, current, "two"); !errors.Is(err, data.ErrNotFound) {
			t.Errorf("replacing %q before there is one: got %v", current, err)
		}
	}
	for _, change := range []struct {
		name string
		save func() error
		want string
	}{
		{"save", func() error { return passwords.Save(t.Context(), ada, "one") }, "one"},
		{"save again", func() error { return passwords.Save(t.Context(), ada, "two") }, "two"},
		{"replace", func() error { return passwords.Replace(t.Context(), ada, "two", "three") }, "three"},
	} {
		if err := change.save(); err != nil {
			t.Fatalf("%s: %v", change.name, err)
		}
		expectPassword(t, passwords, ada, change.want)
	}
	if err := passwords.Replace(t.Context(), ada, "two", "four"); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("replacing an old password: got %v", err)
	}
	expectPassword(t, passwords, data.ID(strings.ToUpper(ada.String())), "three")
	if _, err := passwords.Find(t.Context(), grace); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("another user: got %v", err)
	}
	if err := passwords.Save(t.Context(), ada, ""); err == nil {
		t.Error("an empty hash was saved")
	}
	for _, err := range []error{passwords.Save(t.Context(), "ada", "one"), passwords.Replace(t.Context(), "", "one", "two")} {
		if !errors.Is(err, auth.ErrInvalidSession) {
			t.Errorf("a malformed user: got %v", err)
		}
	}
}

func checkSimultaneousReplacements(t *testing.T, passwords auth.Passwords) {
	if err := passwords.Save(t.Context(), ada, "original"); err != nil {
		t.Fatal(err)
	}
	var attempt atomic.Int64
	succeeded := simultaneously(func() error {
		return passwords.Replace(t.Context(), ada, "original", "replacement "+strconv.FormatInt(attempt.Add(1), 10))
	})
	if hash, err := passwords.Find(t.Context(), ada); err != nil || succeeded != 1 || !strings.HasPrefix(hash, "replacement ") {
		t.Errorf("%d replacements won and left %q, %v", succeeded, hash, err)
	}
}

func checkPasswordCancellation(t *testing.T, passwords auth.Passwords) {
	if err := passwords.Save(t.Context(), ada, "one"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, findErr := passwords.Find(ctx, ada)
	for _, err := range []error{findErr, passwords.Save(ctx, ada, "two"), passwords.Replace(ctx, ada, "one", "two")} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	}
	expectPassword(t, passwords, ada, "one")
}

func checkResetToken(t *testing.T, tokens auth.ResetTokens) {
	first, second := requestReset(t, tokens, ada), requestReset(t, tokens, ada)
	if len(first) < 2*minimumIDLength || first == second {
		t.Errorf("weak or repeated tokens: %q and %q", first, second)
	}
	selector, secret, _ := strings.Cut(first, ".")
	_, other, _ := strings.Cut(second, ".")
	for _, wrong := range []string{"", ".", "nope", selector, selector + ".", secret, selector + "." + other, first + "x", " " + first} {
		if reset, err := tokens.Consume(t.Context(), wrong); !errors.Is(err, data.ErrNotFound) || reset != (auth.ResetToken{}) {
			t.Errorf("%q: got %+v, %v", wrong, reset, err)
		}
	}
	reset, err := tokens.Consume(t.Context(), first)
	if err != nil || reset.UserID != ada || reset.Email != "ada@example.com" || time.Until(reset.ExpiresAt) > time.Hour {
		t.Errorf("got %+v, %v", reset, err)
	}
	if _, err := tokens.Consume(t.Context(), first); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("a used token: got %v", err)
	}
	if _, err := tokens.Consume(t.Context(), second); err != nil {
		t.Errorf("the other token: got %v", err)
	}
}

func checkSimultaneousResets(t *testing.T, tokens auth.ResetTokens) {
	token := requestReset(t, tokens, ada)
	succeeded := simultaneously(func() error {
		_, err := tokens.Consume(t.Context(), token)
		return err
	})
	if succeeded != 1 {
		t.Errorf("the token worked %d times", succeeded)
	}
}

func checkInvalidResets(t *testing.T, tokens auth.ResetTokens) {
	later := time.Now().Add(time.Hour)
	for name, reset := range map[string]auth.ResetToken{
		"no email":        {UserID: ada, ExpiresAt: later},
		"no expiry":       {UserID: ada, Email: "ada@example.com"},
		"already expired": {UserID: ada, Email: "ada@example.com", ExpiresAt: time.Now().Add(-time.Second)},
	} {
		if token, err := tokens.Create(t.Context(), reset); !errors.Is(err, auth.ErrInvalidToken) || token != "" {
			t.Errorf("%s: got %q, %v", name, token, err)
		}
	}
	if _, err := tokens.Create(t.Context(), auth.ResetToken{UserID: "ada", Email: "ada@example.com", ExpiresAt: later}); !errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("a malformed user: got %v", err)
	}
	brief, err := tokens.Create(t.Context(), auth.ResetToken{UserID: ada, Email: "ada@example.com", ExpiresAt: time.Now().Add(briefly)})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, time.Now().Add(briefly))
	if _, err := tokens.Consume(t.Context(), brief); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("an expired token: got %v", err)
	}
}

func checkDeletedResets(t *testing.T, tokens auth.ResetTokens) {
	first, second, other := requestReset(t, tokens, ada), requestReset(t, tokens, ada), requestReset(t, tokens, grace)
	if err := tokens.DeleteUser(t.Context(), ada); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{first, second} {
		if _, err := tokens.Consume(t.Context(), token); !errors.Is(err, data.ErrNotFound) {
			t.Errorf("a deleted token: got %v", err)
		}
	}
	if reset, err := tokens.Consume(t.Context(), other); err != nil || reset.UserID != grace {
		t.Errorf("another user's token: got %+v, %v", reset, err)
	}
	if err := tokens.DeleteUser(t.Context(), ""); !errors.Is(err, auth.ErrInvalidSession) {
		t.Errorf("no user: got %v", err)
	}
}

func checkResetCancellation(t *testing.T, tokens auth.ResetTokens) {
	token := requestReset(t, tokens, ada)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, createErr := tokens.Create(ctx, auth.ResetToken{UserID: ada, Email: "ada@example.com", ExpiresAt: time.Now().Add(time.Hour)})
	_, consumeErr := tokens.Consume(ctx, token)
	for _, err := range []error{createErr, consumeErr, tokens.DeleteUser(ctx, ada)} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	}
	if _, err := tokens.Consume(t.Context(), token); err != nil {
		t.Errorf("a canceled request used the token: %v", err)
	}
}

func requestReset(t *testing.T, tokens auth.ResetTokens, user data.ID) string {
	t.Helper()
	token, err := tokens.Create(t.Context(), auth.ResetToken{UserID: user, Email: "ada@example.com", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func expectPassword(t *testing.T, passwords auth.Passwords, user data.ID, want string) {
	t.Helper()
	if hash, err := passwords.Find(t.Context(), user); err != nil || hash != want {
		t.Errorf("got %q, %v, want %q", hash, err, want)
	}
}

func waitUntil(t *testing.T, moment time.Time) {
	t.Helper()
	ctx, cancel := context.WithDeadline(t.Context(), moment)
	defer cancel()
	<-ctx.Done()
}
