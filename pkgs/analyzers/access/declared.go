package access

import (
	"go/ast"
	"go/types"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func (found *inspector) cover() {
	for _, registered := range found.calls {
		paths, handlers := []scope{found.scopeOf(registered.method.X)}, registered.call.Args
		switch registered.method.Sel.Name {
		case "Use":
			paths, handlers = found.usePaths(paths[0], handlers)
		case "Group":
			paths, handlers = []scope{found.under(paths[0], handlers[0])}, handlers[1:]
		default:
			continue
		}
		declared := found.declared(handlers)
		for _, path := range paths {
			found.coverage = append(found.coverage, coverage{scope: path, access: declared, from: registered.method.Sel.Pos(), until: registered.until})
		}
	}
}

func (found *inspector) usePaths(parent scope, arguments []ast.Expr) ([]scope, []ast.Expr) {
	if len(arguments) == 0 {
		return nil, nil
	}
	if basic, ok := found.pass.TypesInfo.TypeOf(arguments[0]).Underlying().(*types.Basic); ok && basic.Info()&types.IsString != 0 {
		return []scope{found.under(parent, arguments[0])}, arguments[1:]
	}
	list, ok := ast.Unparen(arguments[0]).(*ast.CompositeLit)
	if !ok {
		if _, isHandler := found.pass.TypesInfo.TypeOf(arguments[0]).Underlying().(*types.Signature); !isHandler {
			return nil, arguments[1:]
		}
		return []scope{parent}, arguments
	}
	paths := make([]scope, 0, len(list.Elts))
	for _, path := range list.Elts {
		paths = append(paths, found.under(parent, path))
	}
	return paths, arguments[1:]
}

func (found *inspector) declared(handlers []ast.Expr) access {
	var declared access
	for _, handler := range handlers {
		switch {
		case found.isConvention(handler, public):
			declared.isPublic = true
		case found.isRequireUser(handler):
			declared.isSignedIn = true
		case found.answers(handler):
			return declared
		}
	}
	return declared
}

func (found *inspector) isConvention(expression ast.Expr, name string) bool {
	object := found.used(expression)
	return object != nil && object.Name() == name && object.Pkg() != nil && object.Pkg().Path() == conventionsPath
}

func (found *inspector) isRequireUser(handler ast.Expr) bool {
	if call, ok := ast.Unparen(handler).(*ast.CallExpr); ok {
		return found.isConvention(call.Fun, location.RequireUser)
	}
	owner, field, ok := found.field(handler)
	return ok && field.Name() == location.RequireUser && owner.Folder == "middlewares"
}

func (found *inspector) answers(handler ast.Expr) bool {
	if _, ok := ast.Unparen(handler).(*ast.FuncLit); ok {
		return true
	}
	owner, _, ok := found.field(handler)
	return ok && owner.Folder == "handlers"
}

func (found *inspector) field(expression ast.Expr) (location.Location, *types.Var, bool) {
	field, ok := found.used(expression).(*types.Var)
	if !ok || !field.IsField() {
		return location.Location{}, nil, false
	}
	owner, ok := location.OfPackage(found.current.Module, field.Pkg())
	return owner, field, ok
}

func (found *inspector) used(expression ast.Expr) types.Object {
	switch expression := ast.Unparen(expression).(type) {
	case *ast.Ident:
		return found.pass.TypesInfo.ObjectOf(expression)
	case *ast.SelectorExpr:
		return found.pass.TypesInfo.ObjectOf(expression.Sel)
	}
	return nil
}
