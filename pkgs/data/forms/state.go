package forms

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

func Fill(document any) State {
	return State{values: encode(reflect.ValueOf(document))}
}

func (state State) WithErrors(problems data.FieldErrors) State {
	merged := data.FieldErrors{}
	maps.Copy(merged, problems)
	maps.Copy(merged, state.errors)
	return newState(state.values, merged)
}

func (state State) Form() url.Values {
	submitted := url.Values{}
	for name, texts := range state.values.texts {
		submitted[name] = slices.Clone(texts)
	}
	return submitted
}

func (state State) IsValid() bool {
	return len(state.errors) == 0
}

func (state State) Value(name string) string {
	return last(state.values.texts[name])
}

func (state State) Values(name string) []string {
	return slices.DeleteFunc(slices.Clone(state.values.texts[name]), func(text string) bool { return text == "" })
}

func (state State) Count(name string) int {
	return state.values.counts[name]
}

func (state State) Error(name string) string {
	return state.messages[name]
}

func (state State) Errors() data.FieldErrors {
	return state.errors
}

func (state State) Problems() []Problem {
	var problems []Problem
	for name, message := range state.errors {
		problems = append(problems, Problem{Field: listItemSuffix.ReplaceAllString(name, ""), Message: message})
	}
	slices.SortFunc(problems, func(left, right Problem) int {
		return cmp.Or(cmp.Compare(left.Field, right.Field), cmp.Compare(left.Message, right.Message))
	})
	return problems
}

func encode(document reflect.Value) entries {
	values := map[string][]string{}
	for _, field := range fieldsOf(document.Type()) {
		encodeField(values, field.name, document.FieldByIndex(field.index))
	}
	return newEntries(values, newShape(document.Type()))
}

func encodeField(values map[string][]string, name string, value reflect.Value) {
	switch {
	case value.Kind() == reflect.Pointer:
		if !value.IsNil() {
			encodeField(values, name, value.Elem())
		}
	case isGroup(value.Type()):
		for _, field := range fieldsOf(value.Type()) {
			encodeField(values, name+"."+field.name, value.FieldByIndex(field.index))
		}
	case value.Kind() == reflect.Slice && isGroup(value.Type().Elem()):
		for index := range value.Len() {
			encodeField(values, itemName(name, index), value.Index(index))
		}
	case value.Kind() == reflect.Slice:
		for index := range value.Len() {
			values[name] = append(values[name], inputText(value.Index(index)))
		}
	default:
		values[name] = []string{inputText(value)}
	}
}

func inputText(value reflect.Value) string {
	if value.Kind() == reflect.Map || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return ""
		}
		return jsonText(value.Interface())
	}
	switch known := value.Interface().(type) {
	case time.Time:
		return timeInput(known)
	case data.Decimal:
		return known.String()
	case float64:
		return strconv.FormatFloat(known, 'f', -1, 64)
	}
	return fmt.Sprint(value.Interface())
}

func timeInput(moment time.Time) string {
	moment = moment.UTC()
	switch {
	case moment.IsZero():
		return ""
	case moment.Truncate(time.Minute).Equal(moment):
		return moment.Format(shortInputLayout)
	}
	return moment.Format(timeInputLayout)
}

func jsonText(value any) string {
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return ""
	}
	return string(content)
}
