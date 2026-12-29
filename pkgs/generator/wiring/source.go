package wiring

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"path"
	"slices"
	"strconv"

	"golang.org/x/tools/go/ast/astutil"
)

func (parsed source) dependencies() (*ast.FieldList, error) {
	return parsed.structure(container)
}

func (parsed source) provided(name string) (*ast.CompositeLit, ast.Expr, error) {
	literal := parsed.literal()
	if literal == nil {
		return nil, nil, fmt.Errorf("%w: there is no %s{...}", ErrUnexpectedShape, container)
	}
	for _, element := range literal.Elts {
		pair, isNamed := element.(*ast.KeyValueExpr)
		if !isNamed {
			return nil, nil, fmt.Errorf("%w: the values of %s{...} have no names", ErrUnexpectedShape, container)
		}
		if key, ok := pair.Key.(*ast.Ident); ok && key.Name == name {
			return literal, pair.Value, nil
		}
	}
	return literal, nil, nil
}

func (parsed source) assigned(name string) ast.Expr {
	var found ast.Expr
	ast.Inspect(parsed.file, func(node ast.Node) bool {
		assignment, ok := node.(*ast.AssignStmt)
		if !ok || found != nil {
			return found == nil
		}
		for index, target := range assignment.Lhs {
			if field, ok := target.(*ast.SelectorExpr); ok && field.Sel.Name == name {
				found = assignment.Rhs[min(index, len(assignment.Rhs)-1)]
			}
		}
		return found == nil
	})
	return found
}

func (parsed source) literal() *ast.CompositeLit {
	var found *ast.CompositeLit
	ast.Inspect(parsed.file, func(node ast.Node) bool {
		if literal, ok := node.(*ast.CompositeLit); ok && found == nil && isContainer(literal.Type) {
			found = literal
		}
		return found == nil
	})
	return found
}

func (parsed source) choice(function string) *ast.SwitchStmt {
	var found *ast.SwitchStmt
	for _, declaration := range parsed.file.Decls {
		declared, ok := declaration.(*ast.FuncDecl)
		if !ok || declared.Recv != nil || declared.Name.Name != function {
			continue
		}
		ast.Inspect(declared, func(node ast.Node) bool {
			if choice, ok := node.(*ast.SwitchStmt); ok && found == nil {
				found = choice
			}
			return found == nil
		})
	}
	return found
}

func (parsed source) refersTo(expression ast.Expr, dependency Dependency) bool {
	if local, ok := expression.(*ast.Ident); ok {
		return dependency.Import == "" && local.Name == dependency.Type
	}
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || dependency.Import == "" || selector.Sel.Name != dependency.Type {
		return false
	}
	owner, ok := selector.X.(*ast.Ident)
	return ok && parsed.imported()[owner.Name] == dependency.Import
}

func (parsed source) imported() map[string]string {
	names := map[string]string{}
	for _, spec := range parsed.file.Imports {
		location, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if spec.Name != nil {
			names[spec.Name.Name] = location
		} else {
			names[packageName(location)] = location
		}
	}
	return names
}

func (parsed source) insert(position token.Pos, text string, imports ...string) ([]byte, error) {
	return parsed.replace(position, position, text, imports...)
}

func (parsed source) replace(start, end token.Pos, text string, imports ...string) ([]byte, error) {
	taken := parsed.imported()
	for _, wanted := range imports {
		if other := taken[packageName(wanted)]; other != "" && other != wanted {
			return nil, fmt.Errorf("%w: %s is imported from %s", ErrConflict, packageName(wanted), other)
		}
	}
	changed, err := newSource(slices.Concat(parsed.content[:parsed.offset(start)], []byte(text), parsed.content[parsed.offset(end):]))
	if err != nil {
		return nil, err
	}
	for _, wanted := range imports {
		astutil.AddImport(changed.files, changed.file, wanted)
	}
	var result bytes.Buffer
	if err := format.Node(&result, changed.files, changed.file); err != nil {
		return nil, err
	}
	return format.Source(result.Bytes())
}

func isContainer(expression ast.Expr) bool {
	switch named := expression.(type) {
	case *ast.Ident:
		return named.Name == container
	case *ast.SelectorExpr:
		return named.Sel.Name == container
	}
	return false
}

func packageName(location string) string {
	return path.Base(location)
}
