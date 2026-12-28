package models

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func ParseMigration(name string, existing []Migration, now time.Time) (Migration, error) {
	migration := Migration{Name: snake(name)}
	if err := checkIdentifier("migration", migration.Name); err != nil {
		return Migration{}, err
	}
	words := strings.Split(migration.Name, "_")
	if last := words[len(words)-1]; buildConstraintSuffixes[last] {
		return Migration{}, fmt.Errorf("%w: migration %q would end in _%s.go, which Go treats differently, choose another name", ErrInvalidName, name, last)
	}
	latest := int64(0)
	for _, other := range existing {
		if other.Name == migration.Name {
			return Migration{}, fmt.Errorf("%w: a migration called %s already exists, %s", ErrInvalidName, other.Name, other.Filename())
		}
		latest = max(latest, other.Version)
	}
	for {
		version, err := strconv.ParseInt(now.UTC().Format(versionLayout), 10, 64)
		if err != nil {
			return Migration{}, err
		}
		if version > latest {
			migration.Version = version
			return migration, nil
		}
		now = parseVersion(latest).Add(time.Second)
	}
}

func ReadMigration(filename string) (Migration, bool) {
	stem, isGo := strings.CutSuffix(filename, ".go")
	digits, name, found := strings.Cut(stem, "_")
	version, err := strconv.ParseInt(digits, 10, 64)
	if !isGo || !found || err != nil || parseVersion(version).IsZero() || strings.HasSuffix(name, "_test") {
		return Migration{}, false
	}
	return Migration{Version: version, Name: name}, true
}

func (migration Migration) Filename() string {
	return fmt.Sprintf("%d_%s.go", migration.Version, migration.Name)
}

func (migration Migration) Variable() string {
	return fmt.Sprintf("migration%d", migration.Version)
}

func parseVersion(version int64) time.Time {
	parsed, err := time.Parse(versionLayout, strconv.FormatInt(version, 10))
	if err != nil {
		return time.Time{}
	}
	return parsed
}
