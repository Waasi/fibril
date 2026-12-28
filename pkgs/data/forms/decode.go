package forms

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func (decoder decoder) decode(value reflect.Value, name string) {
	switch {
	case value.Kind() == reflect.Pointer:
		if decoder.isAbsent(value.Type().Elem(), name) {
			return
		}
		value.Set(reflect.New(value.Type().Elem()))
		decoder.decode(value.Elem(), name)
	case isGroup(value.Type()):
		for _, field := range fieldsOf(value.Type()) {
			decoder.decode(value.FieldByIndex(field.index), name+"."+field.name)
		}
	case value.Kind() == reflect.Slice && isGroup(value.Type().Elem()):
		for index := range decoder.values.counts[name] {
			item := reflect.New(value.Type().Elem()).Elem()
			decoder.decode(item, itemName(name, index))
			value.Set(reflect.Append(value, item))
		}
	case value.Kind() == reflect.Slice:
		for _, text := range decoder.values.texts[name] {
			if text == "" {
				continue
			}
			item := reflect.New(value.Type().Elem()).Elem()
			decoder.set(item, name, text)
			value.Set(reflect.Append(value, item))
		}
	default:
		if text := last(decoder.values.texts[name]); text != "" {
			decoder.set(value, name, text)
		}
	}
}

func (decoder decoder) isAbsent(target reflect.Type, name string) bool {
	if !isGroup(target) {
		return last(decoder.values.texts[name]) == ""
	}
	inside := map[string][]string{}
	for entered, values := range decoder.values.texts {
		if strings.HasPrefix(entered, name+".") {
			inside[entered] = values
		}
	}
	return isBlank(inside)
}

func (decoder decoder) set(value reflect.Value, name, text string) {
	if err := scalarDecoderFor(value.Type())(value, text); err != nil {
		label := inflect.Label(name[strings.LastIndex(name, ".")+1:])
		decoder.errors[name] = label + " " + err.Error() + "."
	}
}

func scalarDecoderFor(target reflect.Type) scalarDecoder {
	switch target {
	case decimalType:
		return setDecimal
	case timeType:
		return setTime
	}
	switch target.Kind() {
	case reflect.String:
		return setString
	case reflect.Bool:
		return setBool
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return setWhole
	case reflect.Float32, reflect.Float64:
		return setFloat
	case reflect.Map, reflect.Interface:
		return setJSON
	}
	return func(reflect.Value, string) error { return errUnsupported }
}

func setString(value reflect.Value, text string) error {
	value.SetString(strings.ReplaceAll(text, "\r\n", "\n"))
	return nil
}

func setBool(value reflect.Value, text string) error {
	parsed, err := strconv.ParseBool(text)
	if err != nil {
		return errNotBool
	}
	value.SetBool(parsed)
	return nil
}

func setWhole(value reflect.Value, text string) error {
	parsed, err := strconv.ParseInt(strings.TrimSpace(text), 10, value.Type().Bits())
	if errors.Is(err, strconv.ErrRange) {
		return errOutOfRange
	}
	if err != nil {
		return errNotWhole
	}
	value.SetInt(parsed)
	return nil
}

func setFloat(value reflect.Value, text string) error {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(text), value.Type().Bits())
	if errors.Is(err, strconv.ErrRange) {
		return errOutOfRange
	}
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return errNotNumber
	}
	value.SetFloat(parsed)
	return nil
}

func setDecimal(value reflect.Value, text string) error {
	parsed, err := data.ParseDecimal(strings.TrimSpace(text))
	if err != nil {
		return errNotNumber
	}
	value.Set(reflect.ValueOf(parsed))
	return nil
}

func setTime(value reflect.Value, text string) error {
	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
			value.Set(reflect.ValueOf(parsed.UTC()))
			return nil
		}
	}
	return errNotTime
}

func setJSON(value reflect.Value, text string) error {
	received := reflect.New(value.Type())
	err := json.Unmarshal([]byte(text), received.Interface())
	switch {
	case err == nil:
		value.Set(received.Elem())
		return nil
	case value.Kind() == reflect.Map:
		return errNotObject
	}
	return errNotJSON
}

func isGroup(target reflect.Type) bool {
	return target.Kind() == reflect.Struct && target != decimalType && target != timeType
}

func last(entered []string) string {
	if len(entered) == 0 {
		return ""
	}
	return entered[len(entered)-1]
}
