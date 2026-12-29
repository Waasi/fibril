package wiring

import (
	"fmt"
	"go/ast"
	"reflect"
	"strconv"
)

func Fields(content []byte, structure string) ([]Field, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	declared, err := parsed.structure(structure)
	if err != nil {
		return nil, err
	}
	var fields []Field
	for _, field := range declared.List {
		for _, name := range field.Names {
			fields = append(fields, Field{Name: name.Name, Type: parsed.text(field.Type), Tag: tagOf(field)})
		}
	}
	return fields, nil
}

func (parsed source) structure(name string) (*ast.FieldList, error) {
	for _, declaration := range parsed.file.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range general.Specs {
			if named, ok := spec.(*ast.TypeSpec); ok && named.Name.Name == name {
				if shape, ok := named.Type.(*ast.StructType); ok {
					return shape.Fields, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("%w: there is no struct %s", ErrUnexpectedShape, name)
}

func tagOf(field *ast.Field) reflect.StructTag {
	if field.Tag == nil {
		return ""
	}
	tag, err := strconv.Unquote(field.Tag.Value)
	if err != nil {
		return ""
	}
	return reflect.StructTag(tag)
}
