package access

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

func (found *inspector) scopeOf(router ast.Expr) scope {
	switch router := ast.Unparen(router).(type) {
	case *ast.Ident:
		return found.scopeOfVariable(found.pass.TypesInfo.ObjectOf(router), router)
	case *ast.CallExpr:
		if method := found.method(router); method != nil {
			return found.scopeOfCall(router, method)
		}
	}
	return scope{origin: router}
}

func (found *inspector) scopeOfVariable(variable types.Object, name *ast.Ident) scope {
	if group, ok := found.groups[variable]; ok {
		if len(found.values[variable]) > 0 {
			return scope{origin: name}
		}
		return found.scopeOfCall(group, found.method(group))
	}
	switch values := found.values[variable]; {
	case len(values) == 0:
		return scope{origin: variable, isKnown: true}
	case len(values) == 1 && values[0] != nil:
		if call, ok := ast.Unparen(values[0]).(*ast.CallExpr); ok && found.method(call) == nil {
			return scope{origin: variable, isKnown: true}
		}
		return found.scopeOf(values[0])
	}
	return scope{origin: name}
}

func (found *inspector) scopeOfCall(call *ast.CallExpr, method *ast.SelectorExpr) scope {
	parent := found.scopeOf(method.X)
	switch method.Sel.Name {
	case "Group", "Route", "RouteChain":
		return found.under(parent, call.Args[0])
	case "Domain":
		return scope{origin: call, path: parent.path, isKnown: parent.isKnown}
	}
	return parent
}

func (found *inspector) under(parent scope, path ast.Expr) scope {
	text, ok := found.text(path)
	parent.isKnown = parent.isKnown && ok
	parent.path = join(parent.path, text)
	return parent
}

func (found *inspector) text(expression ast.Expr) (string, bool) {
	value := found.pass.TypesInfo.Types[expression].Value
	if value == nil || value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(value), true
}

func join(prefix, path string) string {
	if path == "" {
		return prefix
	}
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimPrefix(path, "/")
}

func (covering coverage) covers(route scope, registered registration) bool {
	position := registered.method.Sel.Pos()
	if !covering.isKnown || !route.isKnown || covering.origin != route.origin || position <= covering.from || position >= covering.until {
		return false
	}
	covered, wanted := segments(strings.TrimSuffix(covering.path, "/*")), segments(route.path)
	if len(covered) > len(wanted) {
		return false
	}
	for index, segment := range covered {
		if !matches(segment, wanted[index]) {
			return false
		}
	}
	return true
}

func matches(covered, wanted string) bool {
	return covered == wanted || isParameter(covered) && !strings.ContainsAny(wanted, "?*+")
}

func isParameter(segment string) bool {
	return strings.HasPrefix(segment, ":") && !strings.ContainsAny(segment[1:], ":<?*+-.\\")
}

func segments(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}
