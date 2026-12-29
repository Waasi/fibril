package wiring

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"

	"github.com/waasi/fibril/pkgs/models"
)

func IsDeclared(content []byte, dependency Dependency) (bool, error) {
	parsed, err := newSource(content)
	if err != nil {
		return false, err
	}
	fields, err := parsed.dependencies()
	if err != nil {
		return false, err
	}
	for _, field := range fields.List {
		for _, name := range field.Names {
			if name.Name != dependency.Name {
				continue
			}
			if !parsed.refersTo(field.Type, dependency) {
				return false, fmt.Errorf("%w: %s.%s already has another type", ErrConflict, container, dependency.Name)
			}
			return true, nil
		}
	}
	return false, nil
}

func Declare(content []byte, dependency Dependency) ([]byte, error) {
	isDeclared, err := IsDeclared(content, dependency)
	if err != nil || isDeclared {
		return unchanged(content, err)
	}
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	fields, err := parsed.dependencies()
	if err != nil {
		return nil, err
	}
	if dependency.Import == "" {
		return parsed.insert(fields.Closing, "\n"+dependency.Name+" "+dependency.Type+"\n")
	}
	field := "\n" + dependency.Name + " " + packageName(dependency.Import) + "." + dependency.Type + "\n"
	return parsed.insert(fields.Closing, field, dependency.Import)
}

func Provided(files []models.File, name string) (string, error) {
	var literal, assigned string
	for _, file := range files {
		parsed, err := newSource(file.Content)
		if err != nil {
			return "", fmt.Errorf("%s: %w", file.Path, err)
		}
		if _, value, err := parsed.provided(name); err == nil && value != nil {
			literal = cmp.Or(literal, parsed.text(value))
		}
		if value := parsed.assigned(name); value != nil {
			assigned = cmp.Or(assigned, parsed.text(value))
		}
	}
	return cmp.Or(literal, assigned), nil
}

func Provide(content []byte, name, value string, imports ...string) ([]byte, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	literal, current, err := parsed.provided(name)
	if err != nil {
		return nil, err
	}
	if current != nil {
		return content, nil
	}
	text := name + ": " + value
	if count := len(literal.Elts); count > 0 {
		last, closing := parsed.offset(literal.Elts[count-1].End()), parsed.offset(literal.Rbrace)
		if bytes.Contains(content[last:closing], []byte(",")) {
			text += ",\n"
		} else {
			text = ", " + text
		}
	}
	return parsed.insert(literal.Rbrace, text, imports...)
}

func AddCase(content []byte, function, value, body string, imports ...string) ([]byte, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	choice := parsed.choice(function)
	if choice == nil {
		return nil, fmt.Errorf("%w: %s has no switch", ErrUnexpectedShape, function)
	}
	position, quoted := choice.Body.Rbrace, strconv.Quote(value)
	for _, statement := range choice.Body.List {
		clause, ok := statement.(*ast.CaseClause)
		if !ok {
			continue
		}
		if clause.List == nil {
			position = clause.Pos()
		}
		for _, option := range clause.List {
			if literal, ok := option.(*ast.BasicLit); ok && literal.Value == quoted {
				return content, nil
			}
		}
	}
	return parsed.insert(position, "case "+quoted+":\n"+body+"\n", imports...)
}

func unchanged(content []byte, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	return content, nil
}

func (parsed source) text(node ast.Node) string {
	return string(parsed.content[parsed.offset(node.Pos()):parsed.offset(node.End())])
}

func (parsed source) offset(position token.Pos) int {
	return parsed.files.Position(position).Offset
}
