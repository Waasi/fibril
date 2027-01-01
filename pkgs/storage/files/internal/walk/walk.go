package walk

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/waasi/fibril/pkgs/models"
)

func FieldsOf(document reflect.Type) []Field {
	if document.Kind() != reflect.Struct {
		return nil
	}
	var fields []Field
	for _, declared := range reflect.VisibleFields(document) {
		name, _, _ := strings.Cut(declared.Tag.Get("json"), ",")
		if name == "-" || !declared.IsExported() || declared.Anonymous && name == "" || isInNamedField(document, declared.Index) {
			continue
		}
		if name == "" {
			name = declared.Name
		}
		fields = append(fields, Field{name, declared})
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

func Map[T any](document T, change func(at Place, file models.StoredFile) models.StoredFile) T {
	copied := reflect.New(reflect.TypeFor[T]()).Elem()
	copied.Set(reflect.ValueOf(document))
	replaceFiles(copied, Place{}, change)
	return copied.Interface().(T)
}

func replaceFiles(value reflect.Value, at Place, change func(at Place, file models.StoredFile) models.StoredFile) {
	switch {
	case value.Type() == FileType:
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
			replaceFiles(copied.Index(index), Place{at.Field, fmt.Sprintf("%s[%d]", at.Path, index)}, change)
		}
		value.Set(copied)
	case value.Kind() == reflect.Struct:
		for _, field := range FieldsOf(value.Type()) {
			inner, err := value.FieldByIndexErr(field.Declared.Index)
			if err != nil {
				continue
			}
			replaceFiles(inner, Place{Joined(at.Field, field.Name), Joined(at.Path, field.Name)}, change)
		}
	}
}

func Joined(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
