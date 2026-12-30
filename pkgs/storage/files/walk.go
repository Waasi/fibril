package files

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/waasi/fibril/pkgs/models"
)

func fieldsOf(document reflect.Type) []documentField {
	if document.Kind() != reflect.Struct {
		return nil
	}
	var fields []documentField
	for _, declared := range reflect.VisibleFields(document) {
		name, _, _ := strings.Cut(declared.Tag.Get("json"), ",")
		if name == "-" || !declared.IsExported() || declared.Anonymous && name == "" || isInNamedField(document, declared.Index) {
			continue
		}
		if name == "" {
			name = declared.Name
		}
		fields = append(fields, documentField{name, declared})
	}
	return fields
}

func isInNamedField(document reflect.Type, index []int) bool {
	for end := 1; end < len(index); end++ {
		parent := document.FieldByIndex(index[:end])
		if name, _, _ := strings.Cut(parent.Tag.Get("json"), ","); name != "" {
			return true
		}
	}
	return false
}

func mapFiles[T any](document T, change func(at place, file models.StoredFile) models.StoredFile) T {
	copied := reflect.New(reflect.TypeFor[T]()).Elem()
	copied.Set(reflect.ValueOf(document))
	replaceFiles(copied, place{}, change)
	return copied.Interface().(T)
}

func replaceFiles(value reflect.Value, at place, change func(at place, file models.StoredFile) models.StoredFile) {
	switch {
	case value.Type() == fileType:
		file := value.Interface().(models.StoredFile)
		if !file.IsZero() {
			value.Set(reflect.ValueOf(change(at, file)))
		}
	case value.Kind() == reflect.Pointer && !value.IsNil() && value.Type().Elem().Kind() == reflect.Struct:
		copied := reflect.New(value.Type().Elem())
		copied.Elem().Set(value.Elem())
		replaceFiles(copied.Elem(), at, change)
		value.Set(copied)
	case value.Kind() == reflect.Slice && !value.IsNil() && value.Type().Elem().Kind() != reflect.Uint8:
		copied := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		reflect.Copy(copied, value)
		for index := range copied.Len() {
			replaceFiles(copied.Index(index), place{at.field, fmt.Sprintf("%s[%d]", at.path, index)}, change)
		}
		value.Set(copied)
	case value.Kind() == reflect.Struct:
		for _, field := range fieldsOf(value.Type()) {
			inner, err := value.FieldByIndexErr(field.declared.Index)
			if err != nil {
				continue
			}
			replaceFiles(inner, place{joined(at.field, field.name), joined(at.path, field.name)}, change)
		}
	}
}

func joined(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
