package wiring

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func Use(content []byte, middleware string) ([]byte, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	owner, call := parsed.middlewares(), parsed.method("Use", isRecovering)
	if owner == "" || call == nil {
		return nil, fmt.Errorf("%w: there is no app.Use(conventions.Recover(), ...) with the project's middlewares", ErrUnexpectedShape)
	}
	if parsed.method("Use", parsed.hasArgument(owner+"."+middleware)) != nil {
		return content, nil
	}
	return parsed.insert(call.Args[len(call.Args)-1].End(), ", "+owner+"."+middleware)
}

func ServeFiles(content []byte) ([]byte, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	if parsed.method("ServeFiles", func(*ast.CallExpr) bool { return true }) != nil {
		return content, nil
	}
	call := parsed.method("Use", isRecovering)
	if call == nil {
		return nil, fmt.Errorf("%w: there is no app.Use(conventions.Recover(), ...)", ErrUnexpectedShape)
	}
	conventions, dependencies := parsed.importedAs(conventionsImport), parsed.parameterAround(call)
	if conventions == "" || dependencies == "" {
		return nil, fmt.Errorf("%w: app.Use(conventions.Recover(), ...) is not in a function that takes types.Deps", ErrUnexpectedShape)
	}
	served := "\n" + parsed.text(call.Fun) + "(" + conventions + ".ServeFiles(storage.NewLinks(" + dependencies + ".Storage)))"
	return parsed.insert(call.End(), served, storageImport)
}

func Chain(content []byte, method, argument string) ([]byte, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	if parsed.method(method, parsed.hasArgument(argument)) != nil {
		return content, nil
	}
	call := parsed.method(method, func(*ast.CallExpr) bool { return true })
	if call == nil {
		return nil, fmt.Errorf("%w: nothing calls %s", ErrUnexpectedShape, method)
	}
	return parsed.insert(call.End(), "."+method+"("+argument+")")
}

func Wrap(content []byte, function string) ([]byte, error) {
	parsed, err := newSource(content)
	if err != nil {
		return nil, err
	}
	literal := parsed.literal()
	if literal == nil {
		return nil, fmt.Errorf("%w: there is no %s{...}", ErrUnexpectedShape, container)
	}
	isWrapped := parsed.call(func(call *ast.CallExpr) bool {
		called, ok := call.Fun.(*ast.Ident)
		return ok && called.Name == function
	}) != nil
	if isWrapped {
		return content, nil
	}
	return parsed.replace(literal.Pos(), literal.End(), function+"("+parsed.text(literal)+")")
}

func (parsed source) hasArgument(argument string) func(call *ast.CallExpr) bool {
	return func(call *ast.CallExpr) bool {
		return slices.ContainsFunc(call.Args, func(given ast.Expr) bool { return parsed.text(given) == argument })
	}
}

func (parsed source) middlewares() string {
	var owner string
	ast.Inspect(parsed.file, func(node ast.Node) bool {
		assignment, ok := node.(*ast.AssignStmt)
		if !ok || assignment.Tok != token.DEFINE || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
			return true
		}
		call, ok := assignment.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		if constructor, ok := call.Fun.(*ast.SelectorExpr); ok && constructor.Sel.Name == "New" && parsed.isMiddlewares(constructor.X) {
			owner = parsed.text(assignment.Lhs[0])
		}
		return true
	})
	return owner
}

func (parsed source) isMiddlewares(expression ast.Expr) bool {
	name, ok := expression.(*ast.Ident)
	return ok && strings.HasSuffix(parsed.imported()[name.Name], "/middlewares")
}

func (parsed source) importedAs(location string) string {
	for name, imported := range parsed.imported() {
		if imported == location {
			return name
		}
	}
	return ""
}

func (parsed source) parameterAround(node ast.Node) string {
	for _, declaration := range parsed.file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || node.Pos() < function.Pos() || node.End() > function.End() {
			continue
		}
		for _, parameter := range function.Type.Params.List {
			if isContainer(parameter.Type) && len(parameter.Names) == 1 && parameter.Names[0].Name != "_" {
				return parameter.Names[0].Name
			}
		}
	}
	return ""
}

func (parsed source) method(name string, matches func(call *ast.CallExpr) bool) *ast.CallExpr {
	return parsed.call(func(call *ast.CallExpr) bool {
		selector, ok := call.Fun.(*ast.SelectorExpr)
		return ok && selector.Sel.Name == name && matches(call)
	})
}

func (parsed source) call(matches func(call *ast.CallExpr) bool) *ast.CallExpr {
	var found *ast.CallExpr
	ast.Inspect(parsed.file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && found == nil && matches(call) {
			found = call
		}
		return found == nil
	})
	return found
}

func isRecovering(use *ast.CallExpr) bool {
	return slices.ContainsFunc(use.Args, func(argument ast.Expr) bool {
		call, ok := argument.(*ast.CallExpr)
		if !ok {
			return false
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		return ok && selector.Sel.Name == "Recover"
	})
}
