package migrate

import (
	"cmp"
	"fmt"
	"io"
	"slices"
)

func NewRunner[DB any](database DB, history History, output io.Writer, migrations []Migration[DB]) (Runner[DB], error) {
	sorted := slices.SortedFunc(slices.Values(migrations), func(left, right Migration[DB]) int {
		return cmp.Compare(left.Version, right.Version)
	})
	for index, migration := range sorted {
		if migration.Up == nil {
			return Runner[DB]{}, fmt.Errorf("%w: %d %s has no Up", ErrInvalid, migration.Version, migration.Name)
		}
		if index > 0 && sorted[index-1].Version == migration.Version {
			return Runner[DB]{}, fmt.Errorf("%w: %s and %s have the same version, %d", ErrInvalid, sorted[index-1].Name, migration.Name, migration.Version)
		}
	}
	return Runner[DB]{database: database, history: history, migrations: sorted, output: output}, nil
}
