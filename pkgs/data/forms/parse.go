package forms

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime"
	"net/url"
	"reflect"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/utils/inflect"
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
		state = state.WithErrors(problems)
	}
	return document, state, nil
}

func readForm(body []byte, document any) (State, error) {
	submitted, err := url.ParseQuery(string(body))
	if err != nil {
		return State{}, ErrMalformed
	}
	maps.DeleteFunc(submitted, func(name string, _ []string) bool { return len(name) > maximumNameLength })
	target := reflect.ValueOf(document).Elem()
	decoder := decoder{values: newEntries(compact(submitted)), errors: data.FieldErrors{}}
	unchanged := encode(target)
	present := map[string]bool{}
	for name := range submitted {
		present[topLevel(name)] = true
	}
	for _, field := range fieldsOf(target.Type()) {
		if !present[field.name] {
			continue
		}
		stored := target.FieldByIndex(field.index)
		received := reflect.New(stored.Type()).Elem()
		decoder.decode(received, field.name)
		if !isSame(received, unchanged, field.name) {
			stored.Set(received)
		}
	}
	return State(decoder), nil
}

func readJSON(body []byte, document any) (State, error) {
	target := reflect.ValueOf(document).Elem()
	received := reflect.New(target.Type())
	var present map[string]json.RawMessage
	if err := json.Unmarshal(body, &present); err != nil {
		return State{}, ErrMalformed
	}
	err := json.Unmarshal(body, received.Interface())
	var mismatch *json.UnmarshalTypeError
	if errors.As(err, &mismatch) && mismatch.Field != "" {
		label := inflect.Label(mismatch.Field[strings.LastIndex(mismatch.Field, ".")+1:])
		return State{values: encode(target), errors: data.FieldErrors{mismatch.Field: label + " has the wrong type."}}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	for _, field := range fieldsOf(target.Type()) {
		if _, ok := present[field.name]; ok {
			target.FieldByIndex(field.index).Set(received.Elem().FieldByIndex(field.index))
		}
	}
	return State{values: encode(target)}, nil
}

func isSame(received reflect.Value, unchanged entries, name string) bool {
	before := reflect.New(received.Type()).Elem()
	decoder := decoder{values: unchanged, errors: data.FieldErrors{}}
	decoder.decode(before, name)
	return len(decoder.errors) == 0 && reflect.DeepEqual(received.Interface(), before.Interface())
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
