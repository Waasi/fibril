package forms

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
)

func Options[T any, PT data.Model[T]](ctx context.Context, store data.Store[T], sortBy string, label func(T) string) ([]Option, error) {
	page, err := store.Find(ctx, data.Query{}.SortBy(sortBy).PageSize(MaximumOptions))
	if err != nil {
		return nil, err
	}
	options := make([]Option, 0, len(page.Items))
	for _, document := range page.Items {
		options = append(options, Option{Value: PT(&document).Base().ID.String(), Label: label(document)})
	}
	return options, nil
}

func Names[T any, PT data.Model[T]](ctx context.Context, store data.Store[T], label func(T) string, ids []data.ID) (map[data.ID]string, error) {
	names := map[data.ID]string{}
	for chunk := range slices.Chunk(ids, MaximumOptions) {
		page, err := store.Find(ctx, data.Where(data.In("id", chunk...)).PageSize(MaximumOptions))
		if err != nil {
			return nil, err
		}
		for _, document := range page.Items {
			names[PT(&document).Base().ID] = label(document)
		}
	}
	return names, nil
}

func References[T any](documents []T, paths ...string) []data.ID {
	found := map[data.ID]bool{}
	for _, document := range documents {
		for _, path := range paths {
			collect(reflect.ValueOf(document), strings.Split(path, "."), found)
		}
	}
	delete(found, "")
	return slices.Sorted(maps.Keys(found))
}

func collect(value reflect.Value, path []string, found map[data.ID]bool) {
	switch {
	case value.Kind() == reflect.Pointer:
		if !value.IsNil() {
			collect(value.Elem(), path, found)
		}
	case value.Kind() == reflect.Slice:
		for index := range value.Len() {
			collect(value.Index(index), path, found)
		}
	case len(path) == 0:
		if id, ok := value.Interface().(data.ID); ok {
			found[id] = true
		}
	case isGroup(value.Type()):
		for _, field := range fieldsOf(value.Type()) {
			if field.name == path[0] {
				collect(value.FieldByIndex(field.index), path[1:], found)
			}
		}
	}
}
