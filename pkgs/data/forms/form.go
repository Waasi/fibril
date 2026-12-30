package forms

import (
	"maps"
	"net/url"
	"reflect"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
)

func readForm(body []byte, document any) (State, error) {
	submitted, err := url.ParseQuery(string(body))
	if err != nil {
		return State{}, ErrMalformed
	}
	maps.DeleteFunc(submitted, func(name string, _ []string) bool { return len(name) > maximumNameLength })
	target := reflect.ValueOf(document).Elem()
	shape := newShape(target.Type())
	values := newEntries(shape.compact(submitted, ""), shape)
	rows := 0
	for _, count := range values.counts {
		if rows += count; rows > maximumRows {
			return State{}, ErrTooManyRows
		}
	}
	form := formReader{
		shape:     shape,
		decoder:   decoder{values: values, errors: data.FieldErrors{}},
		unchanged: encode(target),
		present:   presentNames(submitted),
	}
	saved := filesOf(target)
	form.readGroup(target, "")
	saved.settle(target, "")
	if form.rows > maximumRows {
		return State{}, ErrTooManyRows
	}
	return newState(form.withUnsubmitted(target), form.decoder.errors), nil
}

func (form *formReader) readGroup(group reflect.Value, prefix string) {
	for _, field := range fieldsOf(group.Type()) {
		if form.present[prefix+field.name] {
			form.read(group.FieldByIndex(field.index), prefix+field.name)
		}
	}
}

func (form *formReader) read(stored reflect.Value, name string) {
	switch {
	case isOptionalGroup(stored.Type()) && !holdsFile(stored.Type()):
		merged := copyGroup(stored)
		form.readGroup(merged.Elem(), name+".")
		if !form.decoder.values.filled[name] && isEmpty(merged.Elem()) {
			stored.SetZero()
			return
		}
		stored.Set(merged)
	case isGroup(stored.Type()) && !holdsFile(stored.Type()):
		form.readGroup(stored, name+".")
	default:
		received := reflect.New(stored.Type()).Elem()
		form.decoder.decode(received, name)
		form.rows += countRows(received)
		if !isSame(received, form.unchanged, name) {
			stored.Set(received)
		}
	}
}

func (form *formReader) withUnsubmitted(target reflect.Value) entries {
	texts := form.decoder.values.texts
	for name, stored := range encode(target).texts {
		field, _, _ := strings.Cut(name, "[")
		if !form.present[field] {
			texts[name] = stored
		}
	}
	return newEntries(texts, form.shape)
}

func presentNames(submitted url.Values) map[string]bool {
	present := map[string]bool{}
	for name := range submitted {
		field, _, isInList := strings.Cut(name, "[")
		if isInList && !listItem.MatchString(name) {
			continue
		}
		present[field] = true
		for index, char := range field {
			if char == '.' {
				present[field[:index]] = true
			}
		}
	}
	return present
}

func isSame(received reflect.Value, unchanged entries, name string) bool {
	before := reflect.New(received.Type()).Elem()
	decoder := decoder{values: unchanged, errors: data.FieldErrors{}}
	decoder.decode(before, name)
	return len(decoder.errors) == 0 && reflect.DeepEqual(received.Interface(), before.Interface())
}

func isOptionalGroup(target reflect.Type) bool {
	return target.Kind() == reflect.Pointer && isGroup(target.Elem())
}

func copyGroup(stored reflect.Value) reflect.Value {
	copied := reflect.New(stored.Type().Elem())
	if !stored.IsNil() && copied.Type().Elem() != fileType {
		copied.Elem().Set(stored.Elem())
	}
	return copied
}

func isEmpty(value reflect.Value) bool {
	if isGroup(value.Type()) {
		for _, field := range fieldsOf(value.Type()) {
			if !isEmpty(value.FieldByIndex(field.index)) {
				return false
			}
		}
		return true
	}
	if value.Kind() == reflect.Slice || value.Kind() == reflect.Map {
		return value.Len() == 0
	}
	if number, ok := value.Interface().(data.Decimal); ok {
		return number.IsZero()
	}
	return value.IsZero()
}
