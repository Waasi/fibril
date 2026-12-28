package pureviews

import (
	"go/ast"
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || current.Folder != "views" {
		return nil, err
	}
	for _, file := range pass.Files {
		if location.IsTestFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if message := importProblem(current.Module, spec); message != "" {
				pass.ReportRangef(spec, "%s", message)
			}
		}
		checkDeps(pass, current.Module, file)
	}
	return nil, nil
}

func importProblem(module string, spec *ast.ImportSpec) string {
	path, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return ""
	}
	if location.IsUnder(path, fiberPath) {
		return fiberMessage
	}
	inModule, ok := location.RelativePath(module, path)
	if ok && location.IsUnder(inModule, "pkgs") && !location.IsUnder(inModule, "pkgs/models") && !location.IsUnder(inModule, "pkgs/utils") {
		return implementationMessage
	}
	return ""
}

func checkDeps(pass *analysis.Pass, module string, file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		name, ok := node.(*ast.Ident)
		if !ok {
			return true
		}
		used := pass.TypesInfo.Uses[name]
		if used != nil && used.Name() == "Deps" && used.Pkg() != nil && used.Pkg().Path() == module+"/types" {
			pass.ReportRangef(name, "%s", depsMessage)
		}
		return true
	})
}
