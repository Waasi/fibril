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

func (request Request) declareAccess(resource *scaffold.Resource) error {
	covered, err := request.coveredPaths()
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

func (request Request) coveredPaths() ([]string, error) {
	source, err := request.read("routers", "routes.go")
	if err != nil {
		return nil, err
	}
	if source == nil {
		if len(request.Formats) == 0 || request.SkipRoutes {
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
	return []string{"/"}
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

func (request Request) scaffoldRoutes(actions []models.Action) (scaffold.Resource, error) {
	resource := request.scaffold(actions)
	return resource, request.declareAccess(&resource)
}
