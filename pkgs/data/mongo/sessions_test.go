package mongo_test

import (
	"cmp"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
	"github.com/waasi/fibril/pkgs/data/storetest"
	"github.com/waasi/fibril/pkgs/models/auth"
)

const (
	member         data.ID = "65a00000000000000000000a"
	removalTimeout         = 20 * time.Second
)

func openSessions(t *testing.T, database mongo.Database, settings auth.Settings) mongo.Sessions {
	t.Helper()
	sessions, err := mongo.NewSessions(database, settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := sessions.CreateIndexes(t.Context()); err != nil {
		t.Fatal(err)
	}
	return sessions
}

func afterEachUpdate(t *testing.T, database mongo.Database, act func()) mongo.Database {
	t.Helper()
	address := cmp.Or(os.Getenv(mongotest.AddressVariable), os.Getenv(mongo.AddressVariable))
	client, err := driver.Connect(options.Client().ApplyURI(address).SetRegistry(documents.Registry).SetMonitor(&event.CommandMonitor{
		Succeeded: func(_ context.Context, succeeded *event.CommandSucceededEvent) {
			if succeeded.CommandName == "update" {
				act()
			}
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return mongo.Database{Database: client.Database(database.Name())}
}

func createSession(t *testing.T, sessions mongo.Sessions, lifetime time.Duration) auth.Session {
	t.Helper()
	created, err := sessions.Create(t.Context(), auth.Session{UserID: member, Kind: auth.PageSession, ExpiresAt: time.Now().Add(lifetime)})
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestMongoSessionsBehaveLikeAnySessions(t *testing.T) {
	storetest.RunSessions(t, func(t *testing.T, settings auth.Settings) auth.Sessions {
		return openSessions(t, mongotest.Database(t), settings)
	})
}

func TestRevokingAlsoEndsASessionThatReplacesOneMeanwhile(t *testing.T) {
	database := mongotest.Database(t)
	sessions := openSessions(t, database, auth.Settings{})
	for name, revoke := range map[string]func(mongo.Sessions, auth.Session) error{
		"family": func(sessions mongo.Sessions, session auth.Session) error {
			return sessions.InvalidateFamily(t.Context(), session.FamilyID)
		},
		"user": func(sessions mongo.Sessions, session auth.Session) error {
			return sessions.InvalidateUser(t.Context(), session.UserID)
		},
	} {
		original := createSession(t, sessions, time.Hour)
		missed := 0
		interrupted := openSessions(t, afterEachUpdate(t, database, func() {
			if missed++; missed <= 2 {
				if _, err := sessions.Create(t.Context(), auth.Session{FamilyID: original.FamilyID, UserID: member, Kind: auth.PageSession, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
					t.Error(err)
				}
			}
		}), auth.Settings{})
		if err := revoke(interrupted, original); err != nil {
			t.Fatal(err)
		}
		if active, err := sessions.Active(t.Context(), member); err != nil || len(active) != 0 || missed < 3 {
			t.Errorf("%s: %d sessions are still active after %d updates, %v", name, len(active), missed, err)
		}
	}
}

func TestSessionSettingsAreChecked(t *testing.T) {
	if _, err := mongo.NewSessions(mongo.Database{}, auth.Settings{Retention: -1}); !errors.Is(err, auth.ErrInvalidSettings) {
		t.Errorf("got %v", err)
	}
}

func TestTheDatabaseHoldsNoUsableSessions(t *testing.T) {
	database := mongotest.Database(t)
	sessions := openSessions(t, database, auth.Settings{})
	first, err := sessions.Create(t.Context(), auth.Session{UserID: member, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := sessions.Rotate(t.Context(), first.RefreshToken, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := database.Collection("sessions").Find(t.Context(), bson.D{})
	if err != nil {
		t.Fatal(err)
	}
	var stored []bson.Raw
	if err := cursor.All(t.Context(), &stored); err != nil || len(stored) != 2 {
		t.Fatalf("%d sessions, %v", len(stored), err)
	}
	for _, document := range stored {
		if !strings.Contains(document.String(), first.FamilyID) {
			t.Errorf("no family in %s", document)
		}
		for _, session := range []auth.Session{first, second} {
			id, secret, _ := strings.Cut(session.RefreshToken, ".")
			if strings.Contains(document.String(), id) || strings.Contains(document.String(), secret) {
				t.Errorf("a usable session is stored: %s", document)
			}
		}
	}
}

func TestChangingTheRetentionUpdatesTheIndex(t *testing.T) {
	database := mongotest.Database(t)
	for _, retention := range []time.Duration{48 * time.Hour, 48 * time.Hour, 72 * time.Hour, 24 * time.Hour} {
		openSessions(t, database, auth.Settings{RefreshLifetime: time.Hour, Retention: retention})
		indexes, err := database.Collection("sessions").Indexes().ListSpecifications(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		removals := map[string]int32{}
		for _, index := range indexes {
			if index.ExpireAfterSeconds != nil {
				removals[index.Name] = *index.ExpireAfterSeconds
			}
		}
		if len(indexes) != 5 || len(removals) != 2 || removals["expiresAt_1"] != 0 || removals["invalidatedAt_1"] != int32(retention.Seconds()) {
			t.Errorf("%s: %d indexes, %v", retention, len(indexes), removals)
		}
	}
	mongotest.ExpectIndexes(t, database.Collection("sessions"), "familyId", "userId")
}

func TestSessionsAreRemovedAfterTheirRetention(t *testing.T) {
	database, shortDatabase := mongotest.Database(t), mongotest.Database(t)
	expectFastRemoval(t, database)
	sessions := openSessions(t, database, auth.Settings{})
	short := openSessions(t, shortDatabase, auth.Settings{RefreshLifetime: time.Second, Retention: time.Second})
	live := createSession(t, sessions, time.Hour)
	invalidated := createSession(t, sessions, 1500*time.Millisecond)
	outdated := createSession(t, short, time.Second)
	if err := errors.Join(sessions.Invalidate(t.Context(), invalidated.ID), short.Invalidate(t.Context(), outdated.ID)); err != nil {
		t.Fatal(err)
	}
	expired := createSession(t, sessions, 1600*time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), removalTimeout)
	defer cancel()
	waitUntilRemoved(ctx, t, sessions, expired)
	waitUntilRemoved(ctx, t, short, outdated)
	for name, kept := range map[string]auth.Session{"live": live, "recently invalidated": invalidated} {
		if _, err := sessions.Find(t.Context(), kept.ID); err != nil {
			t.Errorf("the %s session: %v", name, err)
		}
	}
}

func expectFastRemoval(t *testing.T, database mongo.Database) {
	t.Helper()
	var settings struct {
		Seconds int `bson:"ttlMonitorSleepSecs"`
	}
	command := bson.D{{Key: "getParameter", Value: 1}, {Key: "ttlMonitorSleepSecs", Value: 1}}
	err := database.Client().Database("admin").RunCommand(t.Context(), command).Decode(&settings)
	if err == nil && settings.Seconds == 1 {
		return
	}
	reason := "start mongod with --setParameter ttlMonitorSleepSecs=1 to see it remove sessions"
	if os.Getenv(mongotest.RequiredVariable) != "" {
		t.Fatal(reason, err)
	}
	t.Skip(reason)
}

func waitUntilRemoved(ctx context.Context, t *testing.T, sessions mongo.Sessions, session auth.Session) {
	t.Helper()
	ticks := time.NewTicker(100 * time.Millisecond)
	defer ticks.Stop()
	for {
		if _, err := sessions.Find(ctx, session.ID); errors.Is(err, data.ErrNotFound) {
			return
		} else if err != nil {
			t.Fatalf("the session was not removed: %v", err)
		}
		<-ticks.C
	}
}

func TestUniqueIndexesRefuseRepeatedValues(t *testing.T) {
	store := open(t)
	if err := errors.Join(store.EnsureUniqueIndexes(t.Context()), store.EnsureUniqueIndexes(t.Context(), "title"), store.EnsureUniqueIndexes(t.Context(), "title")); err != nil {
		t.Fatal(err)
	}
	seed(t, store, invoice{Title: "one"}, invoice{Title: "two"})
	if _, err := store.Create(t.Context(), invoice{Title: "one"}); !driver.IsDuplicateKeyError(err) {
		t.Errorf("got %v", err)
	}
}

func TestUniqueIndexesCoverEveryKindOfValue(t *testing.T) {
	amount, err := bson.ParseDecimal128("-12.50")
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]any{
		"text": "one", "an id": bson.NewObjectID(), "a number": -7, "zero": 0, "a large number": int64(1) << 40, "a fraction": 1.5, "a decimal": amount,
		"a date": time.Date(1950, 1, 2, 0, 0, 0, 0, time.UTC), "no date": time.Time{}, "a yes or no": false, "bytes": []byte("one"), "a group": bson.D{{Key: "city", Value: "Paris"}}, "a list": bson.A{"one"},
	} {
		store := open(t)
		if err := store.EnsureUniqueIndexes(t.Context(), "value"); err != nil {
			t.Fatal(err)
		}
		document := bson.D{{Key: "value", Value: value}}
		if _, err := store.Collection().InsertOne(t.Context(), document); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Collection().InsertOne(t.Context(), document); !driver.IsDuplicateKeyError(err) {
			t.Errorf("%s: a repeated value got %v", name, err)
		}
	}
}

func TestSearchesUseUniqueIndexes(t *testing.T) {
	store := open(t)
	if err := store.EnsureUniqueIndexes(t.Context(), "value"); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]any{"text": "one", "an id": bson.NewObjectID(), "a number": 7, "a date": time.Now()} {
		search := bson.D{{Key: "find", Value: store.Collection().Name()}, {Key: "filter", Value: bson.D{{Key: "value", Value: value}}}}
		plan, err := store.Collection().Database().RunCommand(t.Context(), bson.D{{Key: "explain", Value: search}}).Raw()
		if err != nil || !strings.Contains(plan.String(), "IXSCAN") {
			t.Errorf("%s: the search doesn't use the index: %s, %v", name, plan, err)
		}
	}
}

func TestUniqueIndexesIgnoreMissingAndEmptyValues(t *testing.T) {
	store := open(t)
	if err := store.EnsureUniqueIndexes(t.Context(), "title"); err != nil {
		t.Fatal(err)
	}
	seed(t, store, invoice{Title: "one"})
	for name, document := range map[string]bson.D{"missing": {}, "null": {{Key: "title", Value: nil}}, "empty": {{Key: "title", Value: ""}}} {
		for range 2 {
			if _, err := store.Collection().InsertOne(t.Context(), document); err != nil {
				t.Errorf("a value that is %s: got %v", name, err)
			}
		}
	}
}

func TestDroppedUniqueIndexesAllowRepeatedValues(t *testing.T) {
	store := open(t)
	if err := mongo.DropUniqueIndex(t.Context(), store.Collection(), "title"); err != nil {
		t.Errorf("without a collection: %v", err)
	}
	if err := store.EnsureUniqueIndexes(t.Context(), "title", "customer"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := mongo.DropUniqueIndex(t.Context(), store.Collection(), "title"); err != nil {
			t.Error(err)
		}
	}
	mongotest.ExpectIndexes(t, store.Collection(), "customer")
	seed(t, store, invoice{Title: "one"}, invoice{Title: "one"})
}
