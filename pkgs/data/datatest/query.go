package datatest

import (
	"fmt"
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
)

func compile(condition data.Condition) (match, error) {
	if condition.Operator == data.All || condition.Operator == data.Any {
		return combine(condition)
	}
	path, err := documents.FieldName(condition.Field)
	if err != nil {
		return nil, err
	}
	content, err := documents.Encode(bson.D{{Key: "value", Value: condition.Value}})
	if err != nil {
		return nil, err
	}
	wanted := content.Lookup("value")
	switch condition.Operator {
	case data.Equals:
		return func(document bson.Raw) bool { return hasEqual(document, path, wanted) }, nil
	case data.NotEquals:
		return func(document bson.Raw) bool { return !hasEqual(document, path, wanted) }, nil
	case data.Greater:
		return ordered(path, wanted, 1), nil
	case data.Less:
		return ordered(path, wanted, -1), nil
	case data.OneOf:
		options := elementsOf(wanted)
		return func(document bson.Raw) bool {
			return slices.ContainsFunc(options, func(option bson.RawValue) bool { return hasEqual(document, path, option) })
		}, nil
	}
	return nil, fmt.Errorf("unknown query operator %d", condition.Operator)
}

func combine(condition data.Condition) (match, error) {
	var parts []match
	for _, part := range condition.Conditions {
		compiled, err := compile(part)
		if err != nil {
			return nil, err
		}
		parts = append(parts, compiled)
	}
	stopsAt := condition.Operator == data.Any
	return func(document bson.Raw) bool {
		return slices.ContainsFunc(parts, func(part match) bool { return part(document) == stopsAt }) == stopsAt
	}, nil
}

func hasEqual(document bson.Raw, path string, wanted bson.RawValue) bool {
	return slices.ContainsFunc(candidates(document, path), func(value bson.RawValue) bool {
		return compareValues(value, wanted) == 0
	})
}

func ordered(path string, wanted bson.RawValue, direction int) match {
	return func(document bson.Raw) bool {
		return slices.ContainsFunc(candidates(document, path), func(value bson.RawValue) bool {
			return rankOf(value) == rankOf(wanted) && !isNaN(value) && !isNaN(wanted) && compareValues(value, wanted) == direction
		})
	}
}

func candidates(document bson.Raw, path string) []bson.RawValue {
	var found []bson.RawValue
	for _, value := range valuesAt(document, path) {
		found = append(found, value)
		found = append(found, elementsOf(value)...)
	}
	return found
}

func valuesAt(document bson.Raw, path string) []bson.RawValue {
	name, rest, isNested := strings.Cut(path, ".")
	value, err := document.LookupErr(name)
	switch {
	case err != nil:
		return []bson.RawValue{missing}
	case !isNested:
		return []bson.RawValue{value}
	case value.Type == bson.TypeEmbeddedDocument:
		return valuesAt(value.Document(), rest)
	case value.Type != bson.TypeArray:
		return []bson.RawValue{missing}
	}
	var found []bson.RawValue
	for _, element := range elementsOf(value) {
		if element.Type == bson.TypeEmbeddedDocument {
			found = append(found, valuesAt(element.Document(), rest)...)
		}
	}
	index, _, isDeeper := strings.Cut(rest, ".")
	if element, err := bson.Raw(value.Value).LookupErr(index); err == nil && (!isDeeper || isContainer(element)) {
		found = append(found, valuesAt(bson.Raw(value.Value), rest)...)
	}
	return found
}

func isContainer(value bson.RawValue) bool {
	return value.Type == bson.TypeEmbeddedDocument || value.Type == bson.TypeArray
}

func elementsOf(value bson.RawValue) []bson.RawValue {
	if value.Type != bson.TypeArray {
		return nil
	}
	elements, err := value.Array().Values()
	if err != nil {
		return nil
	}
	return elements
}
