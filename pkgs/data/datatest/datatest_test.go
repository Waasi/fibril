package datatest_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/data/storetest"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func TestTheInMemoryStoreBehavesLikeAnyStore(t *testing.T) {
	storetest.Run(t, func(*testing.T) data.Store[storetest.Invoice] {
		return datatest.NewStore[storetest.Invoice]()
	})
}

func TestInMemorySessionsBehaveLikeAnySessions(t *testing.T) {
	storetest.RunSessions(t, func(t *testing.T, settings auth.Settings) auth.Sessions {
		sessions, err := datatest.NewSessionsWith(settings)
		if err != nil {
			t.Fatal(err)
		}
		return sessions
	})
	if _, err := datatest.NewSessionsWith(auth.Settings{Retention: -1}); !errors.Is(err, auth.ErrInvalidSettings) {
		t.Errorf("got %v", err)
	}
}

func TestTheInMemoryStoreCanBeSharedBetweenRequests(t *testing.T) {
	store := datatest.NewStore[storetest.Invoice]()
	var requests sync.WaitGroup
	for range 20 {
		requests.Go(func() {
			created, err := store.Create(t.Context(), storetest.Invoice{Title: "one"})
			if err != nil {
				t.Error(err)
			}
			if _, err := store.UpdateByID(t.Context(), created.ID, storetest.Invoice{Title: "two"}); err != nil {
				t.Error(err)
			}
		})
	}
	requests.Wait()
	if count, err := store.Count(t.Context(), data.Where(data.Equal("title", "two"))); err != nil || count != 20 {
		t.Errorf("%d documents, %v", count, err)
	}
}

func TestPasswordsInMemoryBehaveLikeAnyPasswords(t *testing.T) {
	storetest.RunPasswords(t, func(*testing.T) auth.Passwords { return datatest.NewPasswords() })
}

func TestResetTokensInMemoryBehaveLikeAnyResetTokens(t *testing.T) {
	storetest.RunResetTokens(t, func(*testing.T) auth.ResetTokens { return datatest.NewResetTokens() })
}
