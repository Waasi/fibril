package mongo_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
	"github.com/waasi/fibril/pkgs/data/storetest"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func TestMongoPasswordsBehaveLikeAnyPasswords(t *testing.T) {
	storetest.RunPasswords(t, func(t *testing.T) auth.Passwords { return mongo.NewPasswords(mongotest.Database(t)) })
}

func TestMongoResetTokensBehaveLikeAnyResetTokens(t *testing.T) {
	storetest.RunResetTokens(t, func(t *testing.T) auth.ResetTokens {
		tokens := mongo.NewResetTokens(mongotest.Database(t))
		if err := tokens.CreateIndexes(t.Context()); err != nil {
			t.Fatal(err)
		}
		return tokens
	})
}

func TestTheDatabaseHoldsNoUsableResetTokensAndRemovesThem(t *testing.T) {
	database := mongotest.Database(t)
	expectFastRemoval(t, database)
	tokens := mongo.NewResetTokens(database)
	for range 2 {
		if err := tokens.CreateIndexes(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	collection := database.Collection("password_resets")
	mongotest.ExpectIndexes(t, collection, "userId", "expiresAt")
	token, err := tokens.Create(t.Context(), auth.ResetToken{UserID: member, Email: "ada@example.com", ExpiresAt: time.Now().Add(time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := collection.FindOne(t.Context(), bson.D{}).Raw()
	if err != nil {
		t.Fatal(err)
	}
	if _, secret, _ := strings.Cut(token, "."); secret == "" || strings.Contains(stored.String(), secret) {
		t.Errorf("the database holds the secret of %s: %s", token, stored)
	}
	expectRemoved(t, collection)
}

func expectRemoved(t *testing.T, collection *driver.Collection) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), removalTimeout)
	defer cancel()
	ticks := time.NewTicker(100 * time.Millisecond)
	defer ticks.Stop()
	for {
		count, err := collection.CountDocuments(ctx, bson.D{})
		if err != nil {
			t.Fatalf("%d documents were not removed: %v", count, err)
		}
		if count == 0 {
			return
		}
		<-ticks.C
	}
}

func TestDuplicateKeysAreReported(t *testing.T) {
	store := mongo.NewStore[storetest.Invoice](mongotest.Database(t), "invoices")
	if err := store.EnsureUniqueIndexes(t.Context(), "title"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(t.Context(), storetest.Invoice{Title: "one"}); err != nil {
		t.Fatal(err)
	}
	other, err := store.Create(t.Context(), storetest.Invoice{Title: "two"})
	if err != nil {
		t.Fatal(err)
	}
	_, createErr := store.Create(t.Context(), storetest.Invoice{Title: "one"})
	other.Title = "one"
	_, updateErr := store.UpdateByID(t.Context(), other.ID, other)
	for name, err := range map[string]error{"create": createErr, "update": updateErr} {
		if !errors.Is(err, data.ErrDuplicate) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestLinkedAccountsLoseTheirPasswordsAndEveryoneIsSignedOut(t *testing.T) {
	database := mongotest.Database(t)
	users, passwords, resets := database.Collection("users"), mongo.NewPasswords(database), mongo.NewResetTokens(database)
	sessions, err := mongo.NewSessions(database, auth.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	if err := mongo.EndLinkedSignIns(t.Context(), database, users, "clerkId"); err != nil {
		t.Errorf("an empty database: %v", err)
	}
	const linked, unlinked, emptied = data.ID("65a000000000000000000001"), data.ID("65a000000000000000000002"), data.ID("65a000000000000000000003")
	tokens, signedIn := map[data.ID]string{}, map[data.ID]auth.Session{}
	for id, user := range map[data.ID]bson.D{linked: {{Key: "clerkId", Value: "user_ada"}}, unlinked: {}, emptied: {{Key: "clerkId", Value: ""}}} {
		_, insertErr := users.InsertOne(t.Context(), append(bson.D{{Key: "_id", Value: id}}, user...))
		token, resetErr := resets.Create(t.Context(), auth.ResetToken{UserID: id, Email: "ada@example.com", ExpiresAt: time.Now().Add(time.Hour)})
		session, sessionErr := sessions.Create(t.Context(), auth.Session{UserID: id, Kind: auth.PageSession, ExpiresAt: time.Now().Add(time.Hour)})
		if err := errors.Join(insertErr, resetErr, sessionErr, passwords.Save(t.Context(), id, "hash")); err != nil {
			t.Fatal(err)
		}
		tokens[id], signedIn[id] = token, session
	}
	for range 2 {
		if err := mongo.EndLinkedSignIns(t.Context(), database, users, "clerkId"); err != nil {
			t.Fatal(err)
		}
	}
	for id, session := range signedIn {
		var want error
		if id == linked {
			want = data.ErrNotFound
		}
		if _, err := passwords.Find(t.Context(), id); !errors.Is(err, want) {
			t.Errorf("the password of %s: got %v", id, err)
		}
		if _, err := resets.Consume(t.Context(), tokens[id]); !errors.Is(err, want) {
			t.Errorf("the reset token of %s: got %v", id, err)
		}
		if found, err := sessions.Find(t.Context(), session.ID); !errors.Is(err, data.ErrNotFound) {
			t.Errorf("the session of %s: got %+v, %v", id, found, err)
		}
	}
}

func TestAPasswordThatCannotBeRemovedStopsTheSwitch(t *testing.T) {
	for _, collection := range []string{"passwords", "password_resets", "sessions"} {
		database := mongotest.Database(t)
		if err := database.CreateView(t.Context(), collection, "elsewhere", bson.A{}); err != nil {
			t.Fatal(err)
		}
		users := database.Collection("users")
		if _, err := users.InsertOne(t.Context(), bson.D{{Key: "clerkId", Value: "user_ada"}}); err != nil {
			t.Fatal(err)
		}
		if err := mongo.EndLinkedSignIns(t.Context(), database, users, "clerkId"); err == nil {
			t.Errorf("%s can't be changed, but the switch went on", collection)
		}
	}
}

func TestTheDocumentedQueryFindsAPassword(t *testing.T) {
	content, err := os.ReadFile("../../../docs/snippets/written/find-password.js")
	if err != nil {
		t.Fatal(err)
	}
	query := regexp.MustCompile(`^db\.(\w+)\.findOne\(\{ (\w+): db\.(\w+)\.findOne\(\{ (\w+): "([^"]+)" \}\)\.(\w+) \}\)\n$`).FindStringSubmatch(string(content))
	if query == nil {
		t.Fatalf("this test can't read %s", content)
	}
	database := mongotest.Database(t)
	id := createPerson(t, mongo.NewStore[person](database, "users"))
	if err := mongo.NewPasswords(database).Save(t.Context(), id, "hash"); err != nil {
		t.Fatal(err)
	}
	var user, password bson.M
	if err := database.Collection(query[3]).FindOne(t.Context(), bson.M{query[4]: query[5]}).Decode(&user); err != nil {
		t.Fatal(err)
	}
	if err := database.Collection(query[1]).FindOne(t.Context(), bson.M{query[2]: user[query[6]]}).Decode(&password); err != nil {
		t.Fatal(err)
	}
	if password["hash"] != "hash" {
		t.Errorf("found %v", password)
	}
}
