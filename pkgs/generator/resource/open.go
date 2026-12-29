package resource

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/models"
)

func HasOpenWrites(source []byte, listed []string) (bool, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	reader := writeReader{
		listed:  listed,
		types:   types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}},
		routers: map[types.Object]router{},
	}
	incomplete := types.Config{Error: func(error) {}}
	if _, err := incomplete.Check("routers", files, []*ast.File{file}, &reader.types); err != nil && len(reader.types.Defs) == 0 {
		return false, err
	}
	var parents []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			closed := parents[len(parents)-1]
			reader.guards = slices.DeleteFunc(reader.guards, func(guard guard) bool { return guard.block == closed })
			parents = parents[:len(parents)-1]
			return true
		}
		parents = append(parents, node)
		reader.read(node, parents)
		return true
	})
	return reader.isOpen, nil
}

func (reader *writeReader) read(node ast.Node, parents []ast.Node) {
	switch node := node.(type) {
	case *ast.FuncType:
		for _, parameter := range node.Params.List {
			for _, name := range parameter.Names {
				variable := reader.types.ObjectOf(name)
				if _, isRead := reader.routers[variable]; !isRead {
					reader.routers[variable] = router{origin: variable, isKnown: true}
				}
			}
		}
	case *ast.AssignStmt:
		reader.assign(node.Lhs, node.Rhs)
	case *ast.ValueSpec:
		if len(node.Values) == 0 {
			return
		}
		names := make([]ast.Expr, 0, len(node.Names))
		for _, name := range node.Names {
			names = append(names, name)
		}
		reader.assign(names, node.Values)
	case *ast.CallExpr:
		if method, ok := node.Fun.(*ast.SelectorExpr); ok && len(node.Args) > 0 {
			reader.readCall(node, method, parents)
		}
	}
}

func (reader *writeReader) assign(targets, values []ast.Expr) {
	for index, target := range targets {
		name, ok := target.(*ast.Ident)
		if !ok {
			continue
		}
		variable := reader.types.ObjectOf(name)
		if variable == nil {
			continue
		}
		if _, isAssigned := reader.routers[variable]; isAssigned || len(targets) != len(values) {
			reader.routers[variable] = router{}
			continue
		}
		reader.routers[variable] = reader.routerOf(values[index])
	}
}

func (reader *writeReader) readCall(call *ast.CallExpr, method *ast.SelectorExpr, parents []ast.Node) {
	parent, arguments, methods := reader.routerOf(method.X), call.Args, []string{strings.ToUpper(method.Sel.Name)}
	switch method.Sel.Name {
	case "Use":
		reader.readUse(parent, call, parents)
		return
	case "Route":
		reader.readRoute(reader.under(parent, arguments[0]), arguments[1:])
		return
	case "Post", "Put", "Patch", "Delete":
	case "All":
		methods = writeMethods
	case "Add":
		methods, arguments = reader.addedWrites(arguments[0]), arguments[1:]
	default:
		return
	}
	if !parent.isChain && len(arguments) > 0 {
		parent, arguments = reader.under(parent, arguments[0]), arguments[1:]
	}
	if len(methods) == 0 || parent.isSignedIn || asksForUser(arguments) || reader.isGuarded(parent) {
		return
	}
	for _, name := range methods {
		if !parent.isKnown || !slices.Contains(reader.listed, name+" /"+strings.TrimPrefix(parent.path, "/")) {
			reader.isOpen = true
		}
	}
}

func (reader *writeReader) readUse(parent router, call *ast.CallExpr, parents []ast.Node) {
	if len(parents) < 3 || !parent.isKnown || !asksForUser(call.Args) {
		return
	}
	block, ok := parents[len(parents)-3].(*ast.BlockStmt)
	if _, isStatement := parents[len(parents)-2].(*ast.ExprStmt); !ok || !isStatement {
		return
	}
	paths, isKnown := reader.usePaths(call.Args)
	if !isKnown {
		return
	}
	for _, path := range paths {
		reader.guards = append(reader.guards, guard{origin: parent.origin, path: joinPaths(parent.path, path), block: block})
	}
}

func (reader *writeReader) readRoute(parent router, arguments []ast.Expr) {
	if len(arguments) == 0 {
		return
	}
	register, ok := arguments[0].(*ast.FuncLit)
	if !ok || len(register.Type.Params.List) != 1 || len(register.Type.Params.List[0].Names) != 1 {
		return
	}
	reader.routers[reader.types.ObjectOf(register.Type.Params.List[0].Names[0])] = parent
}

func (reader *writeReader) routerOf(expression ast.Expr) router {
	switch expression := ast.Unparen(expression).(type) {
	case *ast.Ident:
		return reader.routers[reader.types.ObjectOf(expression)]
	case *ast.CallExpr:
		method, ok := expression.Fun.(*ast.SelectorExpr)
		if !ok {
			return router{}
		}
		parent := reader.routerOf(method.X)
		switch method.Sel.Name {
		case "Group", "RouteChain":
			if len(expression.Args) == 0 {
				return router{}
			}
			parent = reader.under(parent, expression.Args[0])
			parent.isChain = method.Sel.Name == "RouteChain"
			parent.isSignedIn = parent.isSignedIn || asksForUser(expression.Args[1:])
			return parent
		case "Get", "Head", "Post", "Put", "Patch", "Delete", "Options", "All", "Add", "Use":
			return parent
		}
	}
	return router{}
}

func (reader *writeReader) under(parent router, path ast.Expr) router {
	text, ok := reader.text(path)
	parent.isKnown = parent.isKnown && ok
	parent.path = joinPaths(parent.path, text)
	return parent
}

func (reader *writeReader) isGuarded(parent router) bool {
	return parent.isKnown && slices.ContainsFunc(reader.guards, func(guard guard) bool {
		return guard.origin == parent.origin && isCovered(models.Route{Path: parent.path}, guard.path)
	})
}

func (reader *writeReader) usePaths(arguments []ast.Expr) ([]string, bool) {
	paths := []string{""}
	for _, argument := range arguments {
		if text, ok := reader.text(argument); ok {
			paths = []string{text}
			continue
		}
		switch argument := argument.(type) {
		case *ast.CompositeLit:
			paths = nil
			for _, element := range argument.Elts {
				text, ok := reader.text(element)
				if !ok {
					return nil, false
				}
				paths = append(paths, text)
			}
		case *ast.FuncLit:
		default:
			if !isMiddleware(argument) && !asksForUser([]ast.Expr{argument}) {
				return nil, false
			}
		}
	}
	return paths, true
}

func (reader *writeReader) addedWrites(list ast.Expr) []string {
	literal, ok := list.(*ast.CompositeLit)
	if !ok {
		return writeMethods
	}
	var added []string
	for _, element := range literal.Elts {
		text, ok := reader.text(element)
		if !ok {
			return writeMethods
		}
		if method := strings.ToUpper(text); slices.Contains(writeMethods, method) {
			added = append(added, method)
		}
	}
	return added
}

func (reader *writeReader) text(expression ast.Expr) (string, bool) {
	value := reader.types.Types[expression].Value
	if value == nil || value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(value), true
}

func asksForUser(handlers []ast.Expr) bool {
	for _, handler := range handlers {
		called := handler
		switch handler := handler.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			called = handler.Fun
		}
		selector, ok := called.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		if selector.Sel.Name == "RequireUser" {
			return true
		}
		if owner, ok := selector.X.(*ast.SelectorExpr); ok && isSelector(owner.X, "router", "handlers") {
			return false
		}
	}
	return false
}

func isCovered(route models.Route, path string) bool {
	prefix, isWildcard := strings.CutSuffix(path, "/*")
	return route.IsUnder(path) || isWildcard && route.IsUnder(prefix)
}

func joinPaths(prefix, path string) string {
	if path == "" {
		return prefix
	}
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimPrefix(path, "/")
}
