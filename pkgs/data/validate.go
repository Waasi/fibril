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

func FieldErrorsOf(err error) (FieldErrors, bool) {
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
		fields[path] = inflect.Label(problem.Field()) + " " + explain(problem) + "."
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
