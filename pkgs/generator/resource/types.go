package resource

import (
	"go/ast"
	"go/types"

	"github.com/waasi/fibril/pkgs/models"
)

type Request struct {
	Root       string
	Module     string
	Resource   models.Resource
	Actions    []models.Action
	Route      *models.Route
	Formats    []models.Format
	SkipRoutes bool
	Overwrite  bool

	RequiresUser bool
}

type Plan struct {
	Files      []models.File
	RouteLines []string
	RoutesFile string
	Unlisted   []string
}

type Removal struct {
	Paths  []string
	Files  []string
	Edited []string
}

type Leftovers struct {
	Stale Removal
	Kept  []string
}

type access struct {
	path       string
	isSignedIn bool
}

type group struct {
	paths       []string
	middlewares []ast.Expr
	isKnown     bool
}

type registration struct {
	Route        models.Route
	IsPlain      bool
	IsSignedIn   bool
	IsNegotiated bool
}

type writeReader struct {
	listed  []string
	types   types.Info
	routers map[types.Object]router
	guards  []guard
	isOpen  bool
}

type router struct {
	origin     types.Object
	path       string
	isKnown    bool
	isSignedIn bool
	isChain    bool
}

type guard struct {
	origin types.Object
	path   string
	block  ast.Node
}
