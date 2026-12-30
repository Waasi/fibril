package forms

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func readJSON(body []byte, document any) (State, error) {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(body, &present); err != nil {
		return State{}, ErrMalformed
	}
	target := reflect.ValueOf(document).Elem()
	reader := jsonReader{errors: data.FieldErrors{}}
	saved := filesOf(target)
	reader.readGroup(target, "", present)
	saved.settle(target, "")
	if reader.rows > maximumRows {
		return State{}, ErrTooManyRows
	}
	return newState(encode(target), reader.errors), nil
}

func (reader *jsonReader) readGroup(group reflect.Value, prefix string, present map[string]json.RawMessage) {
	for _, field := range fieldsOf(group.Type()) {
		if content, ok := present[field.name]; ok {
			reader.read(group.FieldByIndex(field.index), prefix+field.name, content)
		}
	}
}

func (reader *jsonReader) read(stored reflect.Value, name string, content json.RawMessage) {
	isOptional := isOptionalGroup(stored.Type())
	if !isOptional && !isGroup(stored.Type()) {
		reader.readValue(stored, name, content)
		return
	}
	if bytes.Equal(content, []byte("null")) {
		stored.SetZero()
		return
	}
	var present map[string]json.RawMessage
	if err := json.Unmarshal(content, &present); err != nil {
		reader.refuse(name, "has the wrong type")
		return
	}
	if !isOptional {
		clearFile(stored)
		reader.readGroup(stored, name+".", present)
		return
	}
	merged := copyGroup(stored)
	reader.readGroup(merged.Elem(), name+".", present)
	stored.Set(merged)
}

func (reader *jsonReader) readValue(stored reflect.Value, name string, content json.RawMessage) {
	if isTooDeep(content) {
		reader.refuse(name, errTooDeep.Error())
		return
	}
	received := reflect.New(stored.Type())
	if err := json.Unmarshal(content, received.Interface()); err != nil {
		reader.refuse(wrongField(name, err), "has the wrong type")
	}
	reader.rows += countRows(received.Elem())
	stored.Set(received.Elem())
}

func (reader *jsonReader) refuse(name, reason string) {
	reader.errors[name] = inflect.Label(name[strings.LastIndex(name, ".")+1:]) + " " + reason + "."
}

func wrongField(name string, err error) string {
	var mismatch *json.UnmarshalTypeError
	if errors.As(err, &mismatch) && mismatch.Field != "" {
		return name + "." + mismatch.Field
	}
	return name
}

func isTooDeep(content []byte) bool {
	depth, isText := 0, false
	for index := 0; index < len(content); index++ {
		switch char := content[index]; {
		case isText && char == '\\':
			index++
		case char == '"':
			isText = !isText
		case isText:
		case char == '[' || char == '{':
			if depth++; depth > maximumDepth {
				return true
			}
		case char == ']' || char == '}':
			depth--
		}
	}
	return false
}
