package password_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/password"
)

func newHasher(t *testing.T, cost password.Cost) password.Hasher {
	t.Helper()
	hasher, err := password.NewHasher(cost)
	if err != nil {
		t.Fatal(err)
	}
	return hasher
}

func TestHashesAreArgon2idWithTheirOwnSalt(t *testing.T) {
	hasher := newHasher(t, password.Cost{})
	first, firstErr := hasher.Hash(t.Context(), "correct horse")
	second, secondErr := hasher.Hash(t.Context(), "correct horse")
	if err := errors.Join(firstErr, secondErr); err != nil || first == second || !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("got %s and %s, %v", first, second, err)
	}
	for attempt, want := range map[string]bool{"correct horse": true, "Correct horse": false, "correct horse ": false, "": false} {
		if got, err := hasher.Verify(t.Context(), first, attempt); err != nil || got != want {
			t.Errorf("%q: got %v, %v", attempt, got, err)
		}
	}
}

func TestHashesOfOtherLibrariesAreVerified(t *testing.T) {
	const reference = "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	hasher := newHasher(t, cheap)
	if isRight, err := hasher.Verify(t.Context(), reference, "password"); err != nil || !isRight {
		t.Errorf("got %v, %v", isRight, err)
	}
	if !hasher.IsOutdated(reference) {
		t.Error("a hash with another cost is up to date")
	}
	if current, err := hasher.Hash(t.Context(), "password"); err != nil || hasher.IsOutdated(current) {
		t.Errorf("%s is outdated, %v", current, err)
	}
}

func TestMalformedHashesAreErrors(t *testing.T) {
	const salt, key = "c29tZXNhbHQ", "CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	hasher := newHasher(t, cheap)
	for _, hash := range []string{
		"", "password", "$2a$10$abcdefghijklmnopqrstuv",
		"$argon2i$v=19$m=64,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=16$m=64,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=0,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=0$" + salt + "$" + key,
		"$argon2id$v=19$m=4294967295,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=1$$" + key,
		"$argon2id$v=19$m=64,t=1,p=1$" + salt + "$",
		"$argon2id$v=19$m=64,t=1,p=1$" + salt + "$not base64",
	} {
		if isRight, err := hasher.Verify(t.Context(), hash, "password"); !errors.Is(err, password.ErrInvalidHash) || isRight {
			t.Errorf("%q: got %v, %v", hash, isRight, err)
		}
	}
	for _, cost := range []password.Cost{{Memory: 64, Passes: 1}, {Memory: 1, Passes: 1, Threads: 1}, {Memory: 64, Threads: 1}, {Memory: 1 << 30, Passes: 1, Threads: 1}} {
		if _, err := password.NewHasher(cost); !errors.Is(err, password.ErrInvalidSettings) {
			t.Errorf("%+v: got %v", cost, err)
		}
	}
}

func TestWaitingForAHashEndsWithTheRequest(t *testing.T) {
	slow := newHasher(t, password.Cost{Memory: 256 * 1024, Passes: 4, Threads: 1})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	results := make(chan error, 200)
	for range cap(results) {
		go func() {
			_, err := slow.Hash(ctx, "password")
			results <- err
		}()
	}
	canceled := 0
	for range cap(results) {
		if err := <-results; errors.Is(err, context.DeadlineExceeded) {
			canceled++
		} else if err != nil {
			t.Error(err)
		}
	}
	if canceled == 0 {
		t.Error("every hash ran, however long the queue was")
	}
}
