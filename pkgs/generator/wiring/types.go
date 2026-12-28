package wiring

import (
	"go/ast"
	"go/token"
)

type Dependency struct {
	Name   string
	Type   string
	Import string
}

type source struct {
	content []byte
	files   *token.FileSet
	file    *ast.File
}
