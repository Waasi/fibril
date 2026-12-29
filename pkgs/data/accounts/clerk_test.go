package accounts_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/accounts"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
)

type clerkMember struct {
	data.Record `bson:",inline"`
	ClerkID     string `json:"clerkId" bson:"clerkId" validate:"required"`
	Email       string `json:"email" bson:"email" validate:"omitempty,email"`
	Plan        string `json:"plan" bson:"plan"`
}

type clerkPeople = accounts.ClerkAccounts[clerkMember, *clerkMember]

type countingStore struct {
	data.Store[clerkMember]
	updates *int
}

type latecomerStore struct {
	data.Store[clerkMember]
	first *sync.Once
}

func (member *clerkMember) SignInEmail() string { return member.Email }

func (member *clerkMember) SetSignInEmail(email string) { member.Email = email }

func (member *clerkMember) ClerkUser() string { return member.ClerkID }

func (member *clerkMember) SetClerkUser(clerkID string) { member.ClerkID = clerkID }

func (store countingStore) UpdateByID(ctx context.Context, id data.ID, member clerkMember) (clerkMember, error) {
	*store.updates++
	return store.Store.UpdateByID(ctx, id, member)
}

func (store latecomerStore) Create(ctx context.Context, member clerkMember) (clerkMember, error) {
	var err error
	store.first.Do(func() {
		member.Email = "older@example.com"
		if _, err = store.Store.Create(ctx, member); err == nil {
			err = data.ErrDuplicate
		}
	})
	if err != nil {
		return clerkMember{}, err
	}
	return store.Store.Create(ctx, member)
}

func openClerkAccounts(store data.Store[clerkMember]) clerkPeople {
	return accounts.NewClerk[clerkMember](store, func() clerkMember { return clerkMember{Plan: "free"} })
}

func TestClerkUsersAreSavedOnce(t *testing.T) {
	updates := 0
	store := countingStore{datatest.NewStore[clerkMember](), &updates}
	people := openClerkAccounts(store)
	created, err := people.SaveClerkUser(t.Context(), "user_ada", "ada@example.com")
	if err != nil || created.ClerkID != "user_ada" || created.Email != "ada@example.com" || created.Plan != "free" || people.IDOf(created).IsZero() {
		t.Fatalf("got %+v, %v", created, err)
	}
	if again, err := people.SaveClerkUser(t.Context(), "user_ada", "ada@example.com"); err != nil || again.ID != created.ID || updates != 0 {
		t.Errorf("the same email: got %+v, %v after %d updates", again, err, updates)
	}
	if changed, err := people.SaveClerkUser(t.Context(), "user_ada", ""); err != nil || changed.ID != created.ID || changed.Email != "" || changed.Plan != "free" || updates != 1 {
		t.Errorf("a removed email: got %+v, %v after %d updates", changed, err, updates)
	}
	if err := people.DeleteByClerkID(t.Context(), "user_ada"); err != nil {
		t.Fatal(err)
	}
	if _, err := people.FindByClerkID(t.Context(), "user_ada"); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("a deleted user: got %v", err)
	}
	if err := people.DeleteByClerkID(t.Context(), "user_ada"); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("deleting twice: got %v", err)
	}
}

func TestSimultaneousFirstRequestsCreateOneClerkUser(t *testing.T) {
	store := datatest.NewStore[clerkMember]()
	people := openClerkAccounts(store)
	var requests sync.WaitGroup
	for range 20 {
		requests.Go(func() {
			if _, err := people.SaveClerkUser(t.Context(), "user_ada", "ada@example.com"); err != nil {
				t.Error(err)
			}
		})
	}
	requests.Wait()
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 1 {
		t.Errorf("%d stored, %v", count, err)
	}
}

func TestAClerkUserCreatedByAnotherServerIsUpdated(t *testing.T) {
	store := latecomerStore{datatest.NewStore[clerkMember](), &sync.Once{}}
	saved, err := openClerkAccounts(store).SaveClerkUser(t.Context(), "user_ada", "ada@example.com")
	if err != nil || saved.Email != "ada@example.com" {
		t.Errorf("got %+v, %v", saved, err)
	}
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 1 {
		t.Errorf("%d stored, %v", count, err)
	}
}

func TestSeveralServersCreateOneClerkUser(t *testing.T) {
	store := mongo.NewStore[clerkMember](mongotest.Database(t), "users")
	if err := store.EnsureUniqueIndexes(t.Context(), "clerkId"); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var servers sync.WaitGroup
	for range 20 {
		people := openClerkAccounts(store)
		servers.Go(func() {
			<-start
			if saved, err := people.SaveClerkUser(t.Context(), "user_ada", "ada@example.com"); err != nil || saved.ClerkID != "user_ada" {
				t.Errorf("got %+v, %v", saved, err)
			}
		})
	}
	close(start)
	servers.Wait()
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 1 {
		t.Errorf("%d stored, %v", count, err)
	}
}

func TestAnotherUsersValueIsNotACreatedClerkUser(t *testing.T) {
	store := mongo.NewStore[clerkMember](mongotest.Database(t), "users")
	if err := store.EnsureUniqueIndexes(t.Context(), "clerkId", "email"); err != nil {
		t.Fatal(err)
	}
	people := openClerkAccounts(store)
	if _, err := people.SaveClerkUser(t.Context(), "user_ada", "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	if saved, err := people.SaveClerkUser(t.Context(), "user_eve", "ada@example.com"); !errors.Is(err, data.ErrDuplicate) {
		t.Errorf("got %+v, %v", saved, err)
	}
}
