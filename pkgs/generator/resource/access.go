package resource

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"

	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

func (request Request) declareAccess(resource *scaffold.Resource, isNew bool) error {
	covered, err := request.coveredPaths(isNew)
	if err != nil {
		return err
	}
	for index, action := range resource.Actions {
		if !slices.ContainsFunc(covered, action.Route.IsUnder) {
			resource.Actions[index].Access = resource.Access
		}
	}
	return nil
}

func (request Request) coveredPaths(isNew bool) ([]string, error) {
	source, err := request.read("routers", "routes.go")
	if err != nil {
		return nil, err
	}
	if source == nil {
		if len(request.Formats) == 0 || !isNew {
			return nil, nil
		}
		return []string{"/" + request.Resource.Collection()}, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, declaration := range file.Decls {
		register, ok := declaration.(*ast.FuncDecl)
		if !ok || register.Name.Name != "Register" || register.Body == nil {
			continue
		}
		for _, statement := range register.Body.List {
			paths = append(paths, declaredPaths(register, statement)...)
		}
	}
	return paths, nil
}

func declaredPaths(register *ast.FuncDecl, statement ast.Stmt) []string {
	expression, ok := statement.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, ok := expression.X.(*ast.CallExpr)
	if !ok || !slices.ContainsFunc(call.Args, isAccess) {
		return nil
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || method.Sel.Name != "Use" || !isParameter(register, method.X) {
		return nil
	}
	switch path := call.Args[0].(type) {
	case *ast.BasicLit:
		return texts(path)
	case *ast.CompositeLit:
		return texts(path.Elts...)
	}
	if isMiddleware(call.Args[0]) {
		return []string{"/"}
	}
	return nil
}

func isMiddleware(expression ast.Expr) bool {
	if call, ok := expression.(*ast.CallExpr); ok {
		expression = call.Fun
	}
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if owner, ok := selector.X.(*ast.Ident); ok {
		return owner.Name == "conventions"
	}
	group, ok := selector.X.(*ast.SelectorExpr)
	return ok && isSelector(group.X, "router", "middlewares")
}

func isAccess(middleware ast.Expr) bool {
	return isSelector(middleware, "conventions", "Public") || isSelector(middleware, "Authentication", "RequireUser")
}

func texts(expressions ...ast.Expr) []string {
	var found []string
	for _, expression := range expressions {
		if literal, ok := expression.(*ast.BasicLit); ok && literal.Kind == token.STRING {
			if text, err := strconv.Unquote(literal.Value); err == nil {
				found = append(found, text)
			}
		}
	}
	return found
}

func (request Request) scaffoldRoutes(actions []models.Action, isNew bool) (scaffold.Resource, error) {
	resource := request.scaffold(actions)
	return resource, request.declareAccess(&resource, isNew)
}
