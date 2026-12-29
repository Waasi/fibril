package clerk_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/waasi/fibril/pkgs/clerk/clerktest"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func advance(t *testing.T, duration time.Duration) {
	t.Helper()
	later, cancel := context.WithTimeout(t.Context(), duration)
	defer cancel()
	<-later.Done()
}

func TestReplacedKeysStopWorking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newFixture(t)
		token := clerktest.NewToken("user_ada")
		token.ExpiresAt = time.Now().Add(time.Hour)
		old := fixture.fake.Sign(t, token)
		if _, err := fixture.bearer(old); err != nil {
			t.Fatal(err)
		}
		fixture.fake.AddKey(t, "ins_second", 2048)
		fixture.fake.RemoveFirstKey()
		current := fixture.fake.Sign(t, token)
		if _, err := fixture.bearer(current); !errors.Is(err, models.ErrNotFound) {
			t.Errorf("a second read within the interval: got %v", err)
		}
		advance(t, time.Minute)
		if _, err := fixture.bearer(current); err != nil {
			t.Errorf("the new key: got %v", err)
		}
		if _, err := fixture.bearer(old); !errors.Is(err, models.ErrNotFound) {
			t.Errorf("the replaced key: got %v", err)
		}
		if reads := fixture.fake.KeyReads(); reads != 2 {
			t.Errorf("%d reads", reads)
		}
	})
}

func TestKeysAreReadAgainAfterAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newFixture(t)
		signed := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
		fixture.fake.Intercept(func(string) error { return errOffline })
		if _, err := fixture.bearer(signed); !errors.Is(err, errOffline) {
			t.Errorf("offline: got %v", err)
		}
		fixture.fake.Intercept(nil)
		advance(t, 2*time.Second)
		if _, err := fixture.bearer(signed); err != nil {
			t.Errorf("online again: got %v", err)
		}
	})
}

func TestAForgedTokenDelaysNobodyElse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newFixture(t)
		token := clerktest.NewToken("user_ada")
		token.ExpiresAt = time.Now().Add(time.Hour)
		signed := fixture.fake.Sign(t, token)
		if _, err := fixture.bearer(signed); err != nil {
			t.Fatal(err)
		}
		stranger := clerktest.New(t)
		stranger.AddKey(t, "ins_forged", 2048)
		forged := stranger.Sign(t, token)
		advance(t, time.Minute)
		answer := make(chan struct{})
		fixture.fake.Intercept(func(string) error {
			<-answer
			return nil
		})
		impatient, leave := context.WithCancel(t.Context())
		results := make(chan error, 2)
		go func() {
			_, err := fixture.provider.Authenticate(impatient, auth.Credentials{Bearer: forged})
			results <- err
		}()
		synctest.Wait()
		go func() {
			_, err := fixture.bearer(forged)
			results <- err
		}()
		synctest.Wait()
		before := time.Now()
		if _, err := fixture.bearer(signed); err != nil || time.Since(before) != 0 {
			t.Errorf("a known key waited %s: %v", time.Since(before), err)
		}
		leave()
		if err := <-results; !errors.Is(err, context.Canceled) {
			t.Errorf("the cancelled request: got %v", err)
		}
		close(answer)
		if err := <-results; !errors.Is(err, models.ErrNotFound) {
			t.Errorf("the other request: got %v", err)
		}
		if reads := fixture.fake.KeyReads(); reads != 2 {
			t.Errorf("%d reads", reads)
		}
	})
}
