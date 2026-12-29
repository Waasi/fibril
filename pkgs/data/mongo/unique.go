package mongo

import (
	"math"
	"reflect"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func hasValue(document reflect.Type, field string) bson.D {
	return bson.D{{Key: field, Value: anyValueOf(typeOf(document, strings.Split(field, ".")))}}
}

func anyValueOf(shape reflect.Type) bson.D {
	switch {
	case shape == nil || encodesItself(shape):
	case shape == idType:
		return bson.D{{Key: "$gte", Value: bson.NilObjectID}}
	case shape == timeType || shape == dateType:
		return bson.D{{Key: "$gte", Value: bson.DateTime(math.MinInt64)}}
	case shape == decimalType || shape.Kind() >= reflect.Int && shape.Kind() <= reflect.Float64:
		return bson.D{{Key: "$gte", Value: math.Inf(-1)}}
	case shape.Kind() == reflect.String:
		return bson.D{{Key: "$gt", Value: ""}}
	}
	return bson.D{{Key: "$type", Value: storedTypes}}
}

func encodesItself(shape reflect.Type) bool {
	return shape == numberTextType || shape.Implements(encoderType) || reflect.PointerTo(shape).Implements(encoderType)
}

func isList(shape reflect.Type) bool {
	return shape.Kind() == reflect.Slice && shape.Elem().Kind() != reflect.Uint8 && !encodesItself(shape)
}

func typeOf(shape reflect.Type, path []string) reflect.Type {
	for shape.Kind() == reflect.Pointer || isList(shape) {
		shape = shape.Elem()
	}
	if len(path) == 0 {
		return shape
	}
	if shape.Kind() != reflect.Struct || encodesItself(shape) {
		return nil
	}
	for _, field := range reflect.VisibleFields(shape) {
		if field.IsExported() && storedName(field) == path[0] {
			return typeOf(field.Type, path[1:])
		}
	}
	return nil
}

func storedName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("bson"), ",")
	if name == "" {
		return strings.ToLower(field.Name)
	}
	return name
}
