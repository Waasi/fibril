package routershape

import (
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || !current.IsResourceIn("routers") {
		return nil, err
	}
	router, _ := location.FindStruct(pass.Pkg, current.Resource+"Router")
	if router == nil {
		location.Report(pass, "types.go must define the struct <Resource>Router for routers/%s.", current.Resource)
		return nil, nil
	}
	constructor, ok := pass.Pkg.Scope().Lookup("New").(*types.Func)
	name := router.Obj().Name()
	switch {
	case !ok:
		location.Report(pass, "new.go must define New(handlers handlers.Handlers, middlewares middlewares.Middlewares) %s.", name)
	case !isBuiltFromRoots(constructor.Signature(), current.Module, router):
		pass.Reportf(constructor.Pos(), "New must take handlers.Handlers and middlewares.Middlewares and return %s as a value.", name)
	}
	return nil, nil
}

func isBuiltFromRoots(signature *types.Signature, module string, router *types.Named) bool {
	params, results := signature.Params(), signature.Results()
	return params.Len() == 2 &&
		types.TypeString(params.At(0).Type(), nil) == module+"/handlers.Handlers" &&
		types.TypeString(params.At(1).Type(), nil) == module+"/middlewares.Middlewares" &&
		results.Len() == 1 && types.Identical(results.At(0).Type(), router)
}
