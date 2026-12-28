package forms

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
)

func Options[T any, PT data.Model[T]](ctx context.Context, store data.Store[T], sortBy string, label func(T) string, chosen []data.ID) (Choices, error) {
	page, err := store.Find(ctx, data.Query{}.SortBy(sortBy).PageSize(MaximumOptions))
	if err != nil {
		return Choices{}, err
	}
	choices := Choices{Options: make([]Option, 0, len(page.Items)), HasMore: page.HasMore}
	unlisted := slices.Clone(chosen)
	for _, document := range page.Items {
		id := PT(&document).Base().ID
		choices.Options = append(choices.Options, Option{Value: id.String(), Label: label(document)})
		unlisted = slices.DeleteFunc(unlisted, func(other data.ID) bool { return other == id })
	}
	if !page.HasMore {
		return choices, nil
	}
	names, err := Names[T, PT](ctx, store, label, unlisted)
	if err != nil && !errors.Is(err, data.ErrInvalidID) {
		return Choices{}, err
	}
	for _, id := range unlisted {
		if name, ok := names[id]; ok {
			choices.Options = append(choices.Options, Option{Value: id.String(), Label: name})
		}
	}
	return choices, nil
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
