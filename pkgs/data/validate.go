package data

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func Validate(document any) error {
	return Validator.Struct(document)
}

func CheckValues(document any, check func(value any) error) error {
	refused := refusedValues{fields: FieldErrors{}}
	refused.collect(reflect.ValueOf(document), "", check)
	if len(refused.causes) == 0 {
		return nil
	}
	return refused
}

func (refused *refusedValues) collect(value reflect.Value, path string, check func(value any) error) {
	switch {
	case value.Type() == idType || value.Type() == decimalType:
		if err := check(value.Interface()); err != nil {
			reason := strings.TrimPrefix(err.Error(), ErrInvalidDecimal.Error()+": ")
			refused.fields[path] = labelOf(path[strings.LastIndex(path, ".")+1:]) + ": " + reason + "."
			refused.causes = append(refused.causes, err)
		}
	case value.Kind() == reflect.Pointer:
		if !value.IsNil() {
			refused.collect(value.Elem(), path, check)
		}
	case value.Kind() == reflect.Slice:
		for index := range value.Len() {
			refused.collect(value.Index(index), fmt.Sprintf("%s[%d]", path, index), check)
		}
	case value.Kind() == reflect.Struct:
		for index := range value.NumField() {
			field := value.Type().Field(index)
			if !field.IsExported() || field.Type == recordType || field.Tag.Get("bson") == "-" {
				continue
			}
			refused.collect(value.Field(index), pathOf(path, field), check)
		}
	}
}

func pathOf(parent string, field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	switch {
	case field.Anonymous && name == "":
		return parent
	case name == "" || name == "-":
		name = field.Name
	}
	if parent == "" {
		return name
	}
	return parent + "." + name
}

func labelOf(name string) string {
	field, _, _ := strings.Cut(name, "[")
	return inflect.Label(field)
}

func FieldErrorsOf(err error) (FieldErrors, bool) {
	var refused refusedValues
	if errors.As(err, &refused) {
		return refused.fields, true
	}
	var explained explainedError
	if errors.As(err, &explained) {
		return explained.FieldErrors(), true
	}
	if errors.Is(err, ErrInvalidID) || errors.Is(err, ErrInvalidDecimal) {
		return FieldErrors{"": "Not saved: " + err.Error() + "."}, true
	}
	var problems validator.ValidationErrors
	if !errors.As(err, &problems) {
		return nil, false
	}
	fields := FieldErrors{}
	for _, problem := range problems {
		_, path, _ := strings.Cut(problem.Namespace(), ".")
		fields[path] = labelOf(problem.Field()) + " " + explain(problem) + "."
	}
	return fields, true
}

func explain(problem validator.FieldError) string {
	bound := problem.Param()
	switch problem.Tag() {
	case "required":
		return "is required" + zeroHint(problem.Kind())
	case "email":
		return "must be an email address"
	case "url", "http_url":
		return "must be a URL"
	case "oneof":
		return "must be one of: " + strings.ReplaceAll(bound, " ", ", ")
	case "gt":
		return "must be " + amount(problem.Kind(), "more than", bound)
	case "lt":
		return "must be " + amount(problem.Kind(), "less than", bound)
	case "min", "gte":
		if bound == "1" && (problem.Kind() == reflect.Slice || problem.Kind() == reflect.Map) {
			return "is required"
		}
		return "must be " + amount(problem.Kind(), "at least", bound)
	case "max", "lte":
		return "must be " + amount(problem.Kind(), "at most", bound)
	case "len":
		return "must be " + amount(problem.Kind(), "exactly", bound)
	}
	return "is invalid"
}

func zeroHint(kind reflect.Kind) string {
	switch kind {
	case reflect.Int, reflect.Int32, reflect.Int64, reflect.Float64:
		return " and can't be 0"
	}
	return ""
}

func amount(kind reflect.Kind, comparison, bound string) string {
	switch kind {
	case reflect.String:
		return fmt.Sprintf("%s %s characters long", comparison, bound)
	case reflect.Slice, reflect.Map, reflect.Array:
		return fmt.Sprintf("%s %s items long", comparison, bound)
	}
	return comparison + " " + bound
}

func newValidator() *validator.Validate {
	created := validator.New(validator.WithRequiredStructEnabled())
	created.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		return name
	})
	created.RegisterCustomTypeFunc(func(field reflect.Value) any {
		return field.Interface().(Decimal).value.InexactFloat64()
	}, Decimal{})
	return created
}
