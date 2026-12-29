package migrate_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data/migrate"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
)

var errBroken = errors.New("broken")

func mark(version int64, name string) migrate.Migration[mongo.Database] {
	return migrate.Migration[mongo.Database]{
		Version: version,
		Name:    name,
		Up: func(ctx context.Context, database mongo.Database) error {
			_, err := database.Collection("marks").InsertOne(ctx, bson.M{"_id": version})
			return err
		},
		Down: func(ctx context.Context, database mongo.Database) error {
			_, err := database.Collection("marks").DeleteOne(ctx, bson.M{"_id": version})
			return err
		},
	}
}

func marks(t *testing.T, database mongo.Database) int64 {
	t.Helper()
	count, err := database.Collection("marks").CountDocuments(t.Context(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func execute(t *testing.T, database mongo.Database, command string, migrations ...migrate.Migration[mongo.Database]) (string, error) {
	t.Helper()
	var output bytes.Buffer
	runner, err := migrate.NewRunner(database, mongo.NewHistory(database), &output, migrations)
	if err != nil {
		t.Fatal(err)
	}
	err = runner.Execute(t.Context(), strings.Fields(command))
	return output.String(), err
}

func TestMigrateStatusAndRollback(t *testing.T) {
	database := mongotest.Database(t)
	migrations := []migrate.Migration[mongo.Database]{mark(3, "c"), mark(1, "a"), mark(2, "b")}
	for _, step := range []struct {
		command string
		output  string
		marks   int64
	}{
		{"status", "pending 1 a\npending 2 b\npending 3 c\n", 0},
		{"down", "0 rolled back\n", 0},
		{"up --dry-run", "up      1 a\nup      2 b\nup      3 c\ndry run: 3 would be migrated, nothing was changed\n", 0},
		{"up", "up      1 a\nup      2 b\nup      3 c\n3 migrated\n", 3},
		{"up", "0 migrated\n", 3},
		{"down", "down    3 c\n1 rolled back\n", 2},
		{"status", "applied 1 a\napplied 2 b\npending 3 c\n", 2},
		{"down 5 --dry-run", "down    2 b\ndown    1 a\ndry run: 2 would be rolled back, nothing was changed\n", 2},
		{"down 5", "down    2 b\ndown    1 a\n2 rolled back\n", 0},
	} {
		output, err := execute(t, database, step.command, migrations...)
		if err != nil || output != step.output || marks(t, database) != step.marks {
			t.Errorf("%s: %q, %v, %d marks", step.command, output, err, marks(t, database))
		}
	}
	for _, command := range []string{"", "sideways", "up 2", "down none", "down 0", "down 1 2", "status now"} {
		if _, err := execute(t, database, command, migrations...); !errors.Is(err, migrate.ErrUsage) {
			t.Errorf("%q: got %v", command, err)
		}
	}
}

func TestFailedMigrationsAreRetried(t *testing.T) {
	database := mongotest.Database(t)
	failing := mark(2, "failing")
	failing.Up = func(context.Context, mongo.Database) error { return errBroken }
	if _, err := execute(t, database, "up", mark(1, "a"), failing, mark(3, "c")); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), "2 failing") {
		t.Errorf("got %v", err)
	}
	if count := marks(t, database); count != 1 {
		t.Errorf("%d migrations left marks, want only the first", count)
	}
	if output, err := execute(t, database, "up", mark(1, "a"), mark(2, "fixed"), mark(3, "c")); err != nil || !strings.HasPrefix(output, "up      2 fixed\nup      3 c\n") {
		t.Errorf("retry: %q, %v", output, err)
	}
}

func TestRollbackStopsWhereItCannotContinue(t *testing.T) {
	database := mongotest.Database(t)
	oneWay := mark(2, "one_way")
	oneWay.Down = nil
	if _, err := execute(t, database, "up", mark(1, "a"), oneWay, mark(3, "c")); err != nil {
		t.Fatal(err)
	}
	if _, err := execute(t, database, "down 3", mark(1, "a"), oneWay, mark(3, "c")); !errors.Is(err, migrate.ErrIrreversible) || marks(t, database) != 2 {
		t.Errorf("no Down: %v, %d marks", err, marks(t, database))
	}
	if output, err := execute(t, database, "status", mark(1, "a")); err != nil || !strings.Contains(output, "applied 2 one_way  (its file is gone)") {
		t.Errorf("status: %q, %v", output, err)
	}
	if _, err := execute(t, database, "down", mark(1, "a")); !errors.Is(err, migrate.ErrMissingCode) {
		t.Errorf("missing file: %v", err)
	}
}

func TestAfterUpRunsOnlyAfterSuccess(t *testing.T) {
	database := mongotest.Database(t)
	failing := mark(1, "failing")
	failing.Up = func(context.Context, mongo.Database) error { return errBroken }
	calls := 0
	for _, migration := range []migrate.Migration[mongo.Database]{failing, mark(1, "fixed"), mark(1, "fixed")} {
		runner, err := migrate.NewRunner(database, mongo.NewHistory(database), &bytes.Buffer{}, []migrate.Migration[mongo.Database]{migration})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = runner.AfterUp(func(context.Context, mongo.Database) error { calls++; return nil }).Up(t.Context())
	}
	if calls != 2 {
		t.Errorf("ran %d times, want 2", calls)
	}
}

func TestEveryStepAfterUpRunsInOrder(t *testing.T) {
	database := mongotest.Database(t)
	var order []string
	step := func(name string, err error) migrate.Step[mongo.Database] {
		return func(context.Context, mongo.Database) error {
			order = append(order, name)
			return err
		}
	}
	runner, err := migrate.NewRunner(database, mongo.NewHistory(database), &bytes.Buffer{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	shared := runner.AfterUp(step("first", nil))
	if _, err := shared.AfterUp(step("second", errBroken)).AfterUp(step("third", nil)).Up(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("got %v", err)
	}
	if _, err := shared.AfterUp(step("other", nil)).Up(t.Context()); err != nil {
		t.Error(err)
	}
	if got := strings.Join(order, " "); got != "first second first other" {
		t.Errorf("ran %s", got)
	}
}

func TestInvalidMigrationsAreRejected(t *testing.T) {
	for name, migrations := range map[string][]migrate.Migration[mongo.Database]{
		"no Up":          {{Version: 1, Name: "empty"}},
		"same versions":  {mark(1, "a"), mark(1, "b")},
		"later repeated": {mark(2, "a"), mark(1, "b"), mark(2, "c")},
	} {
		if _, err := migrate.NewRunner(mongo.Database{}, mongo.History{}, &bytes.Buffer{}, migrations); !errors.Is(err, migrate.ErrInvalid) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
