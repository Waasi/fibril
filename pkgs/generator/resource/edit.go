package resource

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"

	"github.com/waasi/fibril/pkgs/models"
)

func handlerFields(source []byte, typeName string) ([]string, error) {
	_, handler, err := findHandler(source, typeName)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, field := range handler.Fields.List {
		for _, name := range field.Names {
			names = append(names, name.Name)
		}
	}
	return names, nil
}

func addFields(source []byte, typeName string, actions []models.Action) ([]byte, error) {
	files, handler, err := findHandler(source, typeName)
	if err != nil {
		return nil, err
	}
	var fields strings.Builder
	for _, action := range actions {
		fmt.Fprintf(&fields, "\n%s fiber.Handler", action.Field())
	}
	return insert(source, files.Position(handler.Fields.Closing).Offset, fields.String()+"\n")
}

func addValues(source []byte, typeName string, actions []models.Action) ([]byte, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	literal := findLiteral(file, typeName)
	if literal == nil {
		return nil, fmt.Errorf("%w: New must return %s{...}", ErrUnexpectedShape, typeName)
	}
	closing := files.Position(literal.Rbrace).Offset
	var values strings.Builder
	if count := len(literal.Elts); count > 0 {
		lastValue := files.Position(literal.Elts[count-1].End()).Offset
		if !bytes.Contains(source[lastValue:closing], []byte(",")) {
			values.WriteString(",")
		}
	}
	for _, action := range actions {
		fmt.Fprintf(&values, "\n%s: %s(deps),", action.Field(), action.Function())
	}
	return insert(source, closing, values.String()+"\n")
}

func appendDeclarations(current, addition []byte) ([]byte, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", current, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	added, err := parser.ParseFile(files, "", addition, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	for _, name := range declaredNames(added) {
		if slices.Contains(declaredNames(file), name) {
			return nil, fmt.Errorf("%w: %s already exists", ErrDuplicateView, name)
		}
	}
	return AddDeclarations(current, addition)
}

func AddDeclarations(current, addition []byte) ([]byte, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", current, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	added, err := parser.ParseFile(files, "", addition, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	known := declaredNames(file)
	for _, spec := range added.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		astutil.AddImport(files, file, path)
	}
	var result bytes.Buffer
	if err := format.Node(&result, files, file); err != nil {
		return nil, err
	}
	for _, declaration := range added.Decls {
		if general, ok := declaration.(*ast.GenDecl); ok && general.Tok == token.IMPORT {
			continue
		}
		if names := namesOf(declaration); len(names) > 0 && slices.Contains(known, names[0]) {
			continue
		}
		start, end := files.Position(declaration.Pos()).Offset, files.Position(declaration.End()).Offset
		result.WriteString("\n")
		result.Write(addition[start:end])
		result.WriteString("\n")
	}
	return format.Source(result.Bytes())
}

func appendTempl(current, addition []byte) []byte {
	_, views, _ := bytes.Cut(addition, []byte("\n"))
	return append(append(bytes.TrimRight(current, "\n"), '\n'), views...)
}

func findHandler(source []byte, typeName string) (*token.FileSet, *ast.StructType, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	var handler *ast.StructType
	ast.Inspect(file, func(node ast.Node) bool {
		if spec, ok := node.(*ast.TypeSpec); ok && spec.Name.Name == typeName {
			handler, _ = spec.Type.(*ast.StructType)
		}
		return handler == nil
	})
	if handler == nil {
		return nil, nil, fmt.Errorf("%w: types.go must define the struct %s", ErrUnexpectedShape, typeName)
	}
	return files, handler, nil
}

func findLiteral(file *ast.File, typeName string) *ast.CompositeLit {
	var found *ast.CompositeLit
	ast.Inspect(file, func(node ast.Node) bool {
		if literal, ok := node.(*ast.CompositeLit); ok && found == nil {
			if name, ok := literal.Type.(*ast.Ident); ok && name.Name == typeName {
				found = literal
			}
		}
		return found == nil
	})
	return found
}

func declaredNames(file *ast.File) []string {
	var names []string
	for _, declaration := range file.Decls {
		names = append(names, namesOf(declaration)...)
	}
	return names
}

func namesOf(declaration ast.Decl) []string {
	var names []string
	switch declaration := declaration.(type) {
	case *ast.FuncDecl:
		if declaration.Recv == nil {
			return []string{declaration.Name.Name}
		}
		receiver := declaration.Recv.List[0].Type
		if pointer, ok := receiver.(*ast.StarExpr); ok {
			receiver = pointer.X
		}
		if name, ok := receiver.(*ast.Ident); ok {
			return []string{name.Name}
		}
	case *ast.GenDecl:
		for _, spec := range declaration.Specs {
			switch spec := spec.(type) {
			case *ast.TypeSpec:
				names = append(names, spec.Name.Name)
			case *ast.ValueSpec:
				for _, name := range spec.Names {
					names = append(names, name.Name)
				}
			}
		}
	}
	return names
}

func insert(source []byte, offset int, text string) ([]byte, error) {
	return format.Source(slices.Concat(source[:offset], []byte(text), source[offset:]))
}
