package mongotest

import (
	"cmp"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data/mongo"
)

func Database(t testing.TB) mongo.Database {
	t.Helper()
	if err := mongo.LoadEnvironment(); err != nil {
		t.Fatal(err)
	}
	address := cmp.Or(os.Getenv(AddressVariable), os.Getenv(mongo.AddressVariable))
	if address == "" {
		unavailable(t, "set "+mongo.AddressVariable+" to a MongoDB connection string")
	}
	database, err := mongo.NewDatabase(address, "fibril_test_"+bson.NewObjectID().Hex())
	if err != nil {
		t.Fatal(err)
	}
	if err := shared.wait(t.Context(), database.Ping, os.Getenv(RequiredVariable) != ""); err != nil {
		unavailable(t, "MongoDB did not answer: "+err.Error())
	}
	t.Cleanup(func() { remove(t, database) })
	return database
}

func (shared *patience) wait(ctx context.Context, ping func(context.Context) error, isRequired bool) error {
	deadline := time.Now().Add(requiredTimeout)
	for {
		err := ping(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || !isRequired || ctx.Err() != nil || shared.isGone.Load() {
			return err
		}
		if !time.Now().Before(deadline) {
			shared.isGone.Store(true)
			return err
		}
	}
}

func remove(t testing.TB, database mongo.Database) {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if err := database.Drop(ctx); err != nil {
		t.Errorf("drop %s: %v", database.Name(), err)
	}
	if err := database.Close(ctx); err != nil {
		t.Error(err)
	}
}

func unavailable(t testing.TB, reason string) {
	t.Helper()
	if os.Getenv(RequiredVariable) != "" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}
