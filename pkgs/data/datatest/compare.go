package datatest

import (
	"bytes"
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
)

func sortKeysOf(query data.Query) ([]sortKey, error) {
	var keys []sortKey
	isLastDescending := false
	for _, order := range query.Orders {
		path, err := documents.FieldName(order.Field)
		if err != nil {
			return nil, err
		}
		isLastDescending = order.Descending
		if !slices.ContainsFunc(keys, func(key sortKey) bool { return key.path == path }) {
			keys = append(keys, sortKey{path, order.Descending})
		}
	}
	return append(keys, sortKey{documents.IDField, isLastDescending}), nil
}

func compareDocuments(left, right bson.Raw, keys []sortKey) int {
	for _, key := range keys {
		result := compareValues(representative(left, key), representative(right, key))
		if result == 0 {
			continue
		}
		if key.descending {
			return -result
		}
		return result
	}
	return 0
}

func representative(document bson.Raw, key sortKey) bson.RawValue {
	var options []bson.RawValue
	for _, value := range sortValuesAt(document, key.path) {
		switch elements := elementsOf(value); {
		case value.Type != bson.TypeArray:
			options = append(options, value)
		case len(elements) == 0:
			options = append(options, bson.RawValue{Type: bson.TypeUndefined})
		default:
			options = append(options, elements...)
		}
	}
	switch {
	case len(options) == 0:
		return missing
	case key.descending:
		return slices.MaxFunc(options, compareValues)
	}
	return slices.MinFunc(options, compareValues)
}

func sortValuesAt(document bson.Raw, path string) []bson.RawValue {
	name, rest, isNested := strings.Cut(path, ".")
	value, err := document.LookupErr(name)
	switch {
	case err != nil:
		return []bson.RawValue{missing}
	case !isNested:
		return []bson.RawValue{value}
	case value.Type == bson.TypeEmbeddedDocument:
		return sortValuesAt(value.Document(), rest)
	case value.Type != bson.TypeArray:
		return []bson.RawValue{missing}
	}
	if index, _, _ := strings.Cut(rest, "."); hasPosition(value, index) {
		return sortValuesAt(bson.Raw(value.Value), rest)
	}
	var found []bson.RawValue
	for _, element := range elementsOf(value) {
		if element.Type == bson.TypeEmbeddedDocument {
			found = append(found, sortValuesAt(element.Document(), rest)...)
		} else {
			found = append(found, missing)
		}
	}
	return found
}

func hasPosition(list bson.RawValue, index string) bool {
	_, err := bson.Raw(list.Value).LookupErr(index)
	return err == nil
}

func rankOf(value bson.RawValue) int {
	return ranks[value.Type]
}

func compareValues(left, right bson.RawValue) int {
	if result := cmp.Compare(rankOf(left), rankOf(right)); result != 0 {
		return result
	}
	switch left.Type {
	case bson.TypeInt32, bson.TypeInt64, bson.TypeDouble, bson.TypeDecimal128:
		return compareNumbers(left, right)
	case bson.TypeString:
		return strings.Compare(left.StringValue(), right.StringValue())
	case bson.TypeBoolean:
		return bytes.Compare(left.Value, right.Value)
	case bson.TypeDateTime:
		return cmp.Compare(left.DateTime(), right.DateTime())
	case bson.TypeEmbeddedDocument, bson.TypeArray:
		return compareElements(bson.Raw(left.Value), bson.Raw(right.Value))
	}
	return bytes.Compare(left.Value, right.Value)
}

func compareElements(left, right bson.Raw) int {
	leftElements, leftErr := left.Elements()
	rightElements, rightErr := right.Elements()
	if leftErr != nil || rightErr != nil {
		return bytes.Compare(left, right)
	}
	return slices.CompareFunc(leftElements, rightElements, func(left, right bson.RawElement) int {
		return cmp.Or(
			cmp.Compare(rankOf(left.Value()), rankOf(right.Value())),
			strings.Compare(left.Key(), right.Key()),
			compareValues(left.Value(), right.Value()),
		)
	})
}

func compareNumbers(left, right bson.RawValue) int {
	leftNumber, leftLimit := numberOf(left)
	rightNumber, rightLimit := numberOf(right)
	if leftLimit != 0 || rightLimit != 0 {
		return cmp.Compare(leftLimit, rightLimit)
	}
	return leftNumber.Cmp(rightNumber)
}

func isNaN(value bson.RawValue) bool {
	if rankOf(value) != ranks[bson.TypeDouble] {
		return false
	}
	_, limit := numberOf(value)
	return limit == notANumber
}

func numberOf(value bson.RawValue) (number decimal.Decimal, limit int) {
	switch value.Type {
	case bson.TypeInt32:
		return decimal.NewFromInt32(value.Int32()), 0
	case bson.TypeInt64:
		return decimal.NewFromInt(value.Int64()), 0
	case bson.TypeDecimal128:
		stored := value.Decimal128()
		if sign := stored.IsInf(); sign != 0 {
			return decimal.Decimal{}, sign
		}
		coefficient, exponent, err := stored.BigInt()
		if err != nil {
			return decimal.Decimal{}, notANumber
		}
		return decimal.NewFromBigInt(coefficient, int32(exponent)), 0
	}
	switch float := value.Double(); {
	case math.IsNaN(float):
		return decimal.Decimal{}, notANumber
	case math.IsInf(float, -1):
		return decimal.Decimal{}, -1
	case math.IsInf(float, 1):
		return decimal.Decimal{}, 1
	default:
		return decimal.NewFromFloatWithExponent(float, smallestExponent), 0
	}
}
