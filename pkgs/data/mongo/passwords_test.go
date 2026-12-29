package mongo_test

import (
	"context"
	"errors"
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
