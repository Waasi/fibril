package viewformats

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/utils"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || !current.IsResourceIn("handlers") {
		return nil, err
	}
	views := current.Module + "/views/" + current.Resource
	for _, file := range pass.Files {
		if utils.IsTestFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				checkFormat(pass, views, current.Resource, call)
			}
			return true
		})
	}
	return nil, nil
}

func checkFormat(pass *analysis.Pass, views, resource string, call *ast.CallExpr) {
	format := calledFunction(pass, call)
	if format == nil || format.Pkg().Path() != conventionsPath || viewFiles[format.Name()] == "" || len(call.Args) != 1 {
		return
	}
	view := calledFunction(pass, call.Args[0])
	if view == nil || view.Pkg().Path() != views || !strings.HasSuffix(view.Name(), format.Name()) {
		pass.ReportRangef(call.Args[0], "Render %s from a view: define a function named <View>%s in views/%s/%s and pass its result here.",
			format.Name(), format.Name(), resource, viewFiles[format.Name()])
	}
}

func calledFunction(pass *analysis.Pass, expression ast.Expr) *types.Func {
	call, ok := ast.Unparen(expression).(*ast.CallExpr)
	if !ok {
		return nil
	}
	function, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || function.Pkg() == nil {
		return nil
	}
	return function
}
