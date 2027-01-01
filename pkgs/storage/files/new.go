package files

import "github.com/waasi/fibril/pkgs/storage"

func New[T any](store storage.Storage) Files[T] {
	settings, err := storage.ReadSettings()
	if err != nil {
		panic(err)
	}
	return Files[T]{storage: store, settings: settings, rules: rulesOf[T]()}
}
