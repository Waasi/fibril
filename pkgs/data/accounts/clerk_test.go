package accounts_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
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
	ClerkID     string `json:"clerkId" bson:"clerkId"`
	Email       string `json:"email" bson:"email" validate:"omitempty,email"`
	Plan        string `json:"plan" bson:"plan"`
}

var errUnreachable = errors.New("the database is unreachable")

type clerkPeople = accounts.ClerkAccounts[clerkMember, *clerkMember]

type countingStore struct {
	data.Store[clerkMember]
	updates *int
}

type latecomerStore struct {
	data.Store[clerkMember]
	first *sync.Once
}

type brokenSearchStore struct {
	data.Store[clerkMember]
}

type overtakenStore struct {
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

func (store brokenSearchStore) Find(context.Context, data.Query) (data.Page[clerkMember], error) {
	return data.Page[clerkMember]{}, errUnreachable
}

func (store overtakenStore) UpdateByID(ctx context.Context, id data.ID, member clerkMember) (clerkMember, error) {
	var err error
	store.first.Do(func() {
		if _, err = store.Create(ctx, clerkMember{ClerkID: member.ClerkID}); err == nil {
			err = data.ErrDuplicate
		}
	})
	if err != nil {
		return clerkMember{}, err
	}
	return store.Store.UpdateByID(ctx, id, member)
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

func seedMembers(t *testing.T, store data.Store[clerkMember], members ...clerkMember) []clerkMember {
	t.Helper()
	var created []clerkMember
	for _, member := range members {
		saved, err := store.Create(t.Context(), member)
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, saved)
	}
	return created
}

func TestAnAccountIsLinkedByItsVerifiedEmail(t *testing.T) {
	for name, email := range map[string]string{"the same": "ada@example.com", "capitals and spaces": " Ada@Example.com "} {
		store := datatest.NewStore[clerkMember]()
		account := seedMembers(t, store, clerkMember{Email: "grace@example.com"}, clerkMember{Email: "ada@example.com", Plan: "paid"})[1]
		for range 2 {
			linked, err := openClerkAccounts(store).SaveClerkUser(t.Context(), "user_ada", email)
			if err != nil || linked.ID != account.ID || linked.ClerkID != "user_ada" || linked.Email != "ada@example.com" || linked.Plan != "paid" {
				t.Errorf("%s: got %+v, %v", name, linked, err)
			}
		}
		if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 2 {
			t.Errorf("%s: %d stored, %v", name, count, err)
		}
	}
}

func TestOnlyOneAccountWithoutAClerkUserIsLinked(t *testing.T) {
	for name, test := range map[string]struct {
		email    string
		existing []clerkMember
	}{
		"no verified email":         {"", []clerkMember{{Email: ""}, {Email: "ada@example.com"}}},
		"another person":            {"ada@example.com", []clerkMember{{Email: "grace@example.com"}}},
		"another Clerk user has it": {"ada@example.com", []clerkMember{{Email: "ada@example.com", ClerkID: "user_eve"}}},
		"several accounts have it":  {"ada@example.com", []clerkMember{{Email: "ada@example.com"}, {Email: "ada@example.com"}}},
	} {
		store := datatest.NewStore[clerkMember]()
		existing := seedMembers(t, store, test.existing...)
		created, err := openClerkAccounts(store).SaveClerkUser(t.Context(), "user_ada", test.email)
		if err != nil || created.ClerkID != "user_ada" || created.Plan != "free" {
			t.Errorf("%s: got %+v, %v", name, created, err)
		}
		for _, before := range existing {
			if after, err := store.FindByID(t.Context(), before.ID); err != nil || after.ClerkID != before.ClerkID || after.Email != before.Email {
				t.Errorf("%s: %+v became %+v, %v", name, before, after, err)
			}
		}
	}
}

func TestAnEmailVerifiedLaterDoesNotLinkButIsLogged(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	store := datatest.NewStore[clerkMember]()
	account := seedMembers(t, store, clerkMember{Email: "ada@example.com"})[0]
	people := openClerkAccounts(store)
	for _, email := range []string{"", "", "ada@example.com", "ada@example.com"} {
		if saved, err := people.SaveClerkUser(t.Context(), "user_ada", email); err != nil || saved.ID == account.ID || saved.Email != email {
			t.Errorf("got %+v, %v", saved, err)
		}
	}
	if text := logged.String(); strings.Count(text, "level=WARN") != 1 || !strings.Contains(text, account.ID.String()) || strings.Contains(text, "ada@example.com") {
		t.Errorf("logged %s", text)
	}
}

func TestAnotherServerCanCreateTheClerkUserBeforeTheLinkIsSaved(t *testing.T) {
	store := overtakenStore{datatest.NewStore[clerkMember](), &sync.Once{}}
	account := seedMembers(t, store, clerkMember{Email: "ada@example.com"})[0]
	saved, err := openClerkAccounts(store).SaveClerkUser(t.Context(), "user_ada", "ada@example.com")
	if err != nil || saved.ID == account.ID || saved.ClerkID != "user_ada" || saved.Email != "ada@example.com" {
		t.Errorf("got %+v, %v", saved, err)
	}
	if after, err := store.FindByID(t.Context(), account.ID); err != nil || after.ClerkID != "" {
		t.Errorf("the account became %+v, %v", after, err)
	}
}

func TestNobodyIsCreatedWhileAccountsCannotBeSearched(t *testing.T) {
	store := brokenSearchStore{datatest.NewStore[clerkMember]()}
	if saved, err := openClerkAccounts(store).SaveClerkUser(t.Context(), "user_ada", "ada@example.com"); !errors.Is(err, errUnreachable) {
		t.Errorf("got %+v, %v", saved, err)
	}
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 0 {
		t.Errorf("%d stored, %v", count, err)
	}
}

func TestSeveralServersLinkOneAccount(t *testing.T) {
	store := mongo.NewStore[clerkMember](mongotest.Database(t), "users")
	if err := store.EnsureUniqueIndexes(t.Context(), "clerkId"); err != nil {
		t.Fatal(err)
	}
	account := seedMembers(t, store, clerkMember{Email: "ada@example.com", Plan: "paid"}, clerkMember{Email: "grace@example.com"})[0]
	start := make(chan struct{})
	var servers sync.WaitGroup
	for range 20 {
		people := openClerkAccounts(store)
		servers.Go(func() {
			<-start
			if saved, err := people.SaveClerkUser(t.Context(), "user_ada", "ada@example.com"); err != nil || saved.ID != account.ID || saved.Plan != "paid" {
				t.Errorf("got %+v, %v", saved, err)
			}
		})
	}
	close(start)
	servers.Wait()
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 2 {
		t.Errorf("%d stored, %v", count, err)
	}
}
