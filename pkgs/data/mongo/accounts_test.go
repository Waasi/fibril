package mongo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
	"github.com/waasi/fibril/pkgs/data/storetest"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type person struct {
	data.Record `bson:",inline"`
	Email       string `bson:"email"`
}

func (person *person) SignInEmail() string { return person.Email }

type signIn struct {
	token   string
	session auth.Session
}

func addSignIn(t *testing.T, database mongo.Database, id data.ID) signIn {
	t.Helper()
	sessions, err := mongo.NewSessions(database, auth.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	token, resetErr := mongo.NewResetTokens(database).Create(t.Context(), auth.ResetToken{UserID: id, Email: "ada@example.com", ExpiresAt: time.Now().Add(time.Hour)})
	session, sessionErr := sessions.Create(t.Context(), auth.Session{UserID: id, Kind: auth.PageSession, ExpiresAt: time.Now().Add(time.Hour)})
	if err := errors.Join(resetErr, sessionErr, mongo.NewPasswords(database).Save(t.Context(), id, "hash")); err != nil {
		t.Fatal(err)
	}
	return signIn{token, session}
}

func expectSignIn(t *testing.T, database mongo.Database, id data.ID, saved signIn, want error) {
	t.Helper()
	sessions, err := mongo.NewSessions(database, auth.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	_, passwordErr := mongo.NewPasswords(database).Find(t.Context(), id)
	_, sessionErr := sessions.Find(t.Context(), saved.session.ID)
	_, resetErr := mongo.NewResetTokens(database).Consume(t.Context(), saved.token)
	for name, err := range map[string]error{"password": passwordErr, "session": sessionErr, "reset token": resetErr} {
		if !errors.Is(err, want) {
			t.Errorf("the %s of %s: got %v, want %v", name, id, err, want)
		}
	}
}

func createPerson(t *testing.T, people mongo.Store[person, *person]) data.ID {
	t.Helper()
	created, err := people.Create(t.Context(), person{Email: "ada@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	return created.ID
}

func TestDeletingAnAccountDeletesItsSignInData(t *testing.T) {
	database := mongotest.Database(t)
	people := mongo.NewStore[person](database, "people")
	deleted, kept := createPerson(t, people), createPerson(t, people)
	lost, stays := addSignIn(t, database, deleted), addSignIn(t, database, kept)
	if err := people.DeleteByID(t.Context(), deleted); err != nil {
		t.Fatal(err)
	}
	expectSignIn(t, database, deleted, lost, data.ErrNotFound)
	expectSignIn(t, database, kept, stays, nil)
}

func TestDeletingAMissingAccountDeletesWhatItLeftBehind(t *testing.T) {
	database := mongotest.Database(t)
	const missing = data.ID("65a000000000000000000001")
	left := addSignIn(t, database, missing)
	if err := mongo.NewStore[person](database, "people").DeleteByID(t.Context(), missing); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("got %v", err)
	}
	expectSignIn(t, database, missing, left, data.ErrNotFound)
}

func TestDeletingOtherModelsKeepsSignInData(t *testing.T) {
	database := mongotest.Database(t)
	invoices := mongo.NewStore[storetest.Invoice](database, "invoices")
	invoice, err := invoices.Create(t.Context(), storetest.Invoice{Title: "one"})
	if err != nil {
		t.Fatal(err)
	}
	saved := addSignIn(t, database, invoice.ID)
	if err := invoices.DeleteByID(t.Context(), invoice.ID); err != nil {
		t.Fatal(err)
	}
	expectSignIn(t, database, invoice.ID, saved, nil)
}

func TestDeletingAnAccountKeepsOtherDocumentsInCollectionsWithTheSameName(t *testing.T) {
	database := mongotest.Database(t)
	people := mongo.NewStore[person](database, "people")
	id := createPerson(t, people)
	for collection, document := range map[string]bson.D{
		"sessions":        {{Key: "userId", Value: id}, {Key: "title", Value: "Morning workout"}},
		"password_resets": {{Key: "userId", Value: id}, {Key: "title", Value: "A request to support"}},
		"passwords":       {{Key: "_id", Value: id}, {Key: "title", Value: "A saved login"}},
	} {
		if _, err := database.Collection(collection).InsertOne(t.Context(), document); err != nil {
			t.Fatal(err)
		}
	}
	if err := people.DeleteByID(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	for _, collection := range []string{"sessions", "password_resets", "passwords"} {
		if count, err := database.Collection(collection).CountDocuments(t.Context(), bson.D{}); err != nil || count != 1 {
			t.Errorf("%s: %d documents left, %v", collection, count, err)
		}
	}
}

func TestSignInDataThatCannotBeDeletedIsAnErrorButTheAccountGoes(t *testing.T) {
	for _, collection := range []string{"passwords", "password_resets", "sessions"} {
		database := mongotest.Database(t)
		if err := database.CreateView(t.Context(), collection, "elsewhere", bson.A{}); err != nil {
			t.Fatal(err)
		}
		people := mongo.NewStore[person](database, "people")
		id := createPerson(t, people)
		for _, attempt := range []string{"first", "second"} {
			if err := people.DeleteByID(t.Context(), id); err == nil || errors.Is(err, data.ErrNotFound) {
				t.Errorf("%s can't be changed, %s attempt: got %v", collection, attempt, err)
			}
		}
		if _, err := people.FindByID(t.Context(), id); !errors.Is(err, data.ErrNotFound) {
			t.Errorf("%s can't be changed, and the account: got %v", collection, err)
		}
	}
}

func TestDeletingSignInDataIsTriedAgain(t *testing.T) {
	for _, collection := range []string{"passwords", "password_resets", "sessions"} {
		database := mongotest.Database(t)
		if err := database.CreateView(t.Context(), collection, "elsewhere", bson.A{}); err != nil {
			t.Fatal(err)
		}
		failures := 0
		recovering := afterEachRefusedDelete(t, database, func() {
			failures++
			if err := database.Collection(collection).Drop(context.Background()); err != nil {
				t.Error(err)
			}
		})
		people := mongo.NewStore[person](recovering, "people")
		if err := people.DeleteByID(t.Context(), createPerson(t, people)); err != nil || failures != 1 {
			t.Errorf("%s failed %d times: got %v", collection, failures, err)
		}
	}
}

func TestAnAccountThatIsNotDeletedKeepsItsSignInData(t *testing.T) {
	database := mongotest.Database(t)
	people := mongo.NewStore[person](database, "people")
	id := createPerson(t, people)
	saved := addSignIn(t, database, id)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := people.DeleteByID(canceled, id); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled request: got %v", err)
	}
	if err := people.DeleteByID(t.Context(), "nope"); err == nil {
		t.Error("an invalid ID was accepted")
	}
	expectSignIn(t, database, id, saved, nil)
}
