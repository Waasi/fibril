package walk

import "reflect"

type Place struct {
	Field string
	Path  string
}

type Field struct {
	Name     string
	Declared reflect.StructField
}
