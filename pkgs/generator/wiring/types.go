package wiring

import (
	"go/ast"
	"go/token"
	"reflect"
)

type Dependency struct {
	Name   string
	Type   string
	Import string
}

type Field struct {
	Name string
	Type string
	Tag  reflect.StructTag
}

type source struct {
	content []byte
	files   *token.FileSet
	file    *ast.File
}
