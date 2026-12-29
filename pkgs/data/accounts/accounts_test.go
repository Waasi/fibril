package accounts_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/accounts"
	"github.com/waasi/fibril/pkgs/data/datatest"
)

type member struct {
	data.Record `bson:",inline"`
	Email       string `json:"email" bson:"email" validate:"required,email"`
	Plan        string `json:"plan" bson:"plan" validate:"required"`
}

func (member *member) SignInEmail() string { return member.Email }

func (member *member) SetSignInEmail(email string) { member.Email = email }

type slowStore struct{ data.Store[member] }

func (store slowStore) FindOne(ctx context.Context, query data.Query) (member, error) {
	found, err := store.Store.FindOne(ctx, query)
	pause, cancel := context.WithTimeout(ctx, 5*time.Millisecond)
	defer cancel()
	<-pause.Done()
	return found, err
}

func openAccounts() (accounts.Accounts[member, *member], data.Store[member]) {
	store := datatest.NewStore[member]()
	return accounts.New[member](slowStore{store}, func() member { return member{Plan: "free"} }), store
}

func TestAccountsAreUsersFoundByEmail(t *testing.T) {
	people, store := openAccounts()
	created, err := people.Create(t.Context(), "ada@example.com")
	if err != nil || created.Plan != "free" || people.EmailOf(created) != "ada@example.com" || people.IDOf(created).IsZero() {
		t.Fatalf("got %+v, %v", created, err)
	}
	byEmail, emailErr := people.FindByEmail(t.Context(), "ada@example.com")
	byID, idErr := people.FindByID(t.Context(), created.ID)
	if emailErr != nil || idErr != nil || byEmail.ID != created.ID || byID.Email != created.Email {
		t.Errorf("got %+v, %v and %+v, %v", byEmail, emailErr, byID, idErr)
	}
	if stored, err := store.FindByID(t.Context(), created.ID); err != nil || stored.Email != "ada@example.com" {
		t.Errorf("the store has %+v, %v", stored, err)
	}
	if err := people.Delete(t.Context(), created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := people.FindByEmail(t.Context(), "ada@example.com"); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("a deleted account: got %v", err)
	}
}

func TestAnEmailHasOneAccount(t *testing.T) {
	people, store := openAccounts()
	var created, refused atomic.Int64
	var requests sync.WaitGroup
	for range 20 {
		requests.Go(func() {
			switch _, err := people.Create(t.Context(), "ada@example.com"); {
			case err == nil:
				created.Add(1)
			case errors.Is(err, data.ErrDuplicate):
				refused.Add(1)
			default:
				t.Error(err)
			}
		})
	}
	requests.Wait()
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || created.Load() != 1 || refused.Load() != 19 || count != 1 {
		t.Errorf("%d created, %d refused, %d stored, %v", created.Load(), refused.Load(), count, err)
	}
	grace, err := people.Create(t.Context(), "grace@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := people.ChangeEmail(t.Context(), grace, "ada@example.com"); !errors.Is(err, data.ErrDuplicate) {
		t.Errorf("a taken email: got %v", err)
	}
	if changed, err := people.ChangeEmail(t.Context(), grace, "hopper@example.com"); err != nil || changed.ID != grace.ID || changed.Email != "hopper@example.com" {
		t.Errorf("got %+v, %v", changed, err)
	}
}

func TestInvalidUsersAreNotCreated(t *testing.T) {
	people, _ := openAccounts()
	_, err := people.Create(t.Context(), "ada")
	if problems, isInvalid := data.FieldErrorsOf(err); !isInvalid || problems["email"] == "" {
		t.Errorf("got %v", err)
	}
}
