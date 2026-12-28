package wiring

import (
	"go/parser"
	"go/token"
)

func newSource(content []byte) (source, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", content, parser.ParseComments|parser.SkipObjectResolution)
	return source{content, files, file}, err
}
