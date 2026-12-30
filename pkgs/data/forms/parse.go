package forms

import (
	"maps"
	"mime"
	"reflect"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
)

func Parse[T any, PT data.Model[T]](contentType string, body []byte, current T) (T, State, error) {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return current, State{}, ErrUnsupported
	}
	document := current
	var state State
	switch mediaType {
	case formMediaType:
		state, err = readForm(body, &document)
	case jsonMediaType:
		state, err = readJSON(body, &document)
	default:
		err = ErrUnsupported
	}
	if err != nil {
		return current, State{}, err
	}
	*PT(&document).Base() = *PT(&current).Base()
	if problems, ok := data.FieldErrorsOf(data.Validate(document)); ok {
		if mediaType == jsonMediaType {
			problems = withoutRejected(problems, state.errors)
		}
		state = state.WithErrors(problems)
	}
	return document, state, nil
}

func withoutRejected(problems, rejected data.FieldErrors) data.FieldErrors {
	isRejected := map[string]bool{}
	for name := range rejected {
		isRejected[topLevel(name)] = true
	}
	maps.DeleteFunc(problems, func(name, _ string) bool { return isRejected[topLevel(name)] })
	return problems
}

func countRows(value reflect.Value) int {
	rows := 0
	switch {
	case value.Kind() == reflect.Pointer:
		if !value.IsNil() {
			rows = countRows(value.Elem())
		}
	case isGroup(value.Type()):
		for _, field := range fieldsOf(value.Type()) {
			rows += countRows(value.FieldByIndex(field.index))
		}
	case value.Kind() == reflect.Slice:
		rows = value.Len()
		for index := 0; isGroup(value.Type().Elem()) && index < value.Len() && rows <= maximumRows; index++ {
			rows += countRows(value.Index(index))
		}
	}
	return rows
}

func fieldsOf(shape reflect.Type) []field {
	var fields []field
	for _, candidate := range reflect.VisibleFields(shape) {
		name, _, _ := strings.Cut(candidate.Tag.Get("json"), ",")
		isNested := len(candidate.Index) > 1
		if candidate.Anonymous && name == "" || !candidate.IsExported() || name == "-" || isNested && isRecordField(shape, candidate.Index) {
			continue
		}
		if name == "" {
			name = candidate.Name
		}
		if shape == fileType && !sentFileFields[name] {
			continue
		}
		fields = append(fields, field{name: name, index: candidate.Index})
	}
	return fields
}

func isRecordField(shape reflect.Type, index []int) bool {
	return shape.FieldByIndex(index[:len(index)-1]).Type == recordType
}

func topLevel(name string) string {
	if end := strings.IndexAny(name, ".["); end >= 0 {
		return name[:end]
	}
	return name
}
