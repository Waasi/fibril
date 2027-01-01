package forms

import (
	"cmp"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

func Text(value any) string {
	content := reflect.ValueOf(value)
	if content.Kind() == reflect.Pointer && !content.IsNil() {
		return Text(content.Elem().Interface())
	}
	if value == nil || content.Kind() == reflect.Pointer {
		return nothing
	}
	switch known := value.(type) {
	case bool:
		if known {
			return "Yes"
		}
		return "No"
	case time.Time:
		if known.IsZero() {
			return nothing
		}
		return known.UTC().Format(timeTextLayout)
	case data.File:
		return cmp.Or(known.Name, nothing)
	case float64:
		return strconv.FormatFloat(known, 'f', -1, 64)
	}
	if text := inputText(content); text != "" {
		return text
	}
	return nothing
}

func Texts(value any) []string {
	var texts []string
	for index := range reflect.ValueOf(value).Len() {
		texts = append(texts, Text(reflect.ValueOf(value).Index(index).Interface()))
	}
	return texts
}

func Files(value any) []data.File {
	var found []data.File
	switch known := value.(type) {
	case data.File:
		found = []data.File{known}
	case *data.File:
		if known != nil {
			found = []data.File{*known}
		}
	case []data.File:
		found = slices.Clone(known)
	}
	return slices.DeleteFunc(found, data.File.IsZero)
}

func IsList(value any) bool {
	return reflect.ValueOf(value).Kind() == reflect.Slice
}

func IsJSON(value any) bool {
	return reflect.ValueOf(value).Kind() == reflect.Map
}

func Named(names map[data.ID]string, value any) any {
	switch known := value.(type) {
	case data.ID:
		if name := names[known]; name != "" {
			return name
		}
	case *data.ID:
		if known != nil {
			return Named(names, *known)
		}
	case []data.ID:
		found := make([]any, 0, len(known))
		for _, id := range known {
			found = append(found, Named(names, id))
		}
		return found
	}
	return value
}
