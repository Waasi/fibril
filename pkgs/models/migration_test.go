package models

import (
	"errors"
	"testing"
	"time"
)

func TestMigrationNamesAndVersions(t *testing.T) {
	now := time.Date(2026, 1, 2, 23, 59, 59, 0, time.UTC)
	first, err := ParseMigration("AddCurrency", nil, now)
	if err != nil || first.Filename() != "20260102235959_add_currency.go" || first.Variable() != "migration20260102235959" {
		t.Fatalf("got %+v, %v", first, err)
	}
	second, err := ParseMigration("add-totals", []Migration{first}, now)
	if err != nil || second.Filename() != "20260103000000_add_totals.go" {
		t.Errorf("same second: %+v, %v", second, err)
	}
	for _, name := range []string{"", "9lives", "a b", "../up", "add_test", "add_linux", "linux", "add_currency"} {
		if _, err := ParseMigration(name, []Migration{first}, now); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q: got %v", name, err)
		}
	}
	if read, ok := ReadMigration(second.Filename()); !ok || read != second {
		t.Errorf("read back %+v, %v", read, ok)
	}
	for _, name := range []string{"all.go", "20260102235959_add.sql", "20260102235959_add_test.go", "2026_add.go", "20261399000000_add.go"} {
		if read, ok := ReadMigration(name); ok {
			t.Errorf("%s was read as %+v", name, read)
		}
	}
}

func TestDatabases(t *testing.T) {
	for name, want := range map[string]Database{"": NoDatabase, "none": NoDatabase, "Mongo": Mongo} {
		if got, err := ParseDatabase(name); err != nil || got != want {
			t.Errorf("%q: got %q, %v", name, got, err)
		}
	}
	if _, err := ParseDatabase("oracle"); !errors.Is(err, ErrUnknownDatabase) {
		t.Errorf("got %v", err)
	}
}
