package access

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

type publicRoutes struct {
	Writes []string
}

type inspector struct {
	pass     *analysis.Pass
	current  location.Location
	listed   []string
	writes   []string
	hasUsers bool
	values   map[types.Object][]ast.Expr
	groups   map[types.Object]*ast.CallExpr
	calls    []registration
	coverage []coverage
}

type registration struct {
	call   *ast.CallExpr
	method *ast.SelectorExpr
	until  token.Pos
}

type scope struct {
	origin  any
	path    string
	isKnown bool
}

type access struct {
	isPublic   bool
	isSignedIn bool
}

type coverage struct {
	scope
	access
	from, until token.Pos
}
