package files

import (
	"fmt"
	"reflect"

	"github.com/waasi/fibril/pkgs/storage"
)

func New[T any](store storage.Storage) Files[T] {
	settings, err := storage.ReadSettings()
	if err != nil {
		panic(err)
	}
	rules := map[string]rule{}
	document := reflect.TypeFor[T]()
	if err := readRules(document, "", nil, rules); err != nil {
		panic(fmt.Errorf("%s.%w", document.Name(), err))
	}
	return Files[T]{storage: store, settings: settings, rules: rules}
}
