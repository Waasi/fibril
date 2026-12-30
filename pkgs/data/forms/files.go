package forms

import (
	"reflect"

	"github.com/waasi/fibril/pkgs/data"
)

func filesOf(document reflect.Value) savedFiles {
	saved := savedFiles{}
	saved.collect(document, "")
	return saved
}

func (saved savedFiles) collect(value reflect.Value, field string) {
	switch {
	case value.Type() == fileType:
		file := value.Interface().(data.File)
		saved[savedFile{field, file.Key}] = file
	case value.Kind() == reflect.Pointer:
		if !value.IsNil() {
			saved.collect(value.Elem(), field)
		}
	case isGroup(value.Type()):
		for _, inner := range fieldsOf(value.Type()) {
			saved.collect(value.FieldByIndex(inner.index), field+"."+inner.name)
		}
	case value.Kind() == reflect.Slice && isGroup(value.Type().Elem()):
		for index := range value.Len() {
			saved.collect(value.Index(index), field)
		}
	}
}

func (saved savedFiles) settle(value reflect.Value, field string) {
	switch {
	case value.Type() == fileType:
		file := value.Interface().(data.File)
		value.Set(reflect.ValueOf(saved.detailsOf(field, file)))
	case isOptionalGroup(value.Type()):
		if value.IsNil() {
			return
		}
		settled := reflect.New(value.Type().Elem())
		settled.Elem().Set(value.Elem())
		saved.settle(settled.Elem(), field)
		if isMissingFile(settled.Elem()) {
			value.SetZero()
			return
		}
		value.Set(settled)
	case isGroup(value.Type()):
		for _, inner := range fieldsOf(value.Type()) {
			saved.settle(value.FieldByIndex(inner.index), field+"."+inner.name)
		}
	case value.Kind() == reflect.Slice && isGroup(value.Type().Elem()) && value.Len() > 0:
		settled := reflect.MakeSlice(value.Type(), 0, value.Len())
		for index := range value.Len() {
			item := reflect.New(value.Type().Elem()).Elem()
			item.Set(value.Index(index))
			saved.settle(item, field)
			if !isMissingFile(item) {
				settled = reflect.Append(settled, item)
			}
		}
		value.Set(settled)
	}
}

func (saved savedFiles) detailsOf(field string, sent data.File) data.File {
	if sent.IsZero() {
		return data.File{}
	}
	if file, isSaved := saved[savedFile{field, sent.Key}]; isSaved {
		return file
	}
	return data.File{Key: sent.Key, Name: sent.Name}
}

func isMissingFile(value reflect.Value) bool {
	return value.Type() == fileType && value.Interface().(data.File).IsZero()
}

func holdsFile(target reflect.Type) bool {
	return target == fileType || target.Kind() == reflect.Pointer && target.Elem() == fileType
}

func clearFile(value reflect.Value) {
	if value.Type() == fileType {
		value.SetZero()
	}
}
