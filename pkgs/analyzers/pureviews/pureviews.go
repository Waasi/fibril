package pureviews

import (
	"go/ast"
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/utils"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || current.Folder != "views" {
		return nil, err
	}
	for _, file := range pass.Files {
		if utils.IsTestFile(pass, file) {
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
	if utils.IsUnder(path, fiberPath) {
		return fiberMessage
	}
	inModule, ok := utils.RelativePath(module, path)
	if ok && utils.IsUnder(inModule, "pkgs") && !utils.IsUnder(inModule, "pkgs/models") && !utils.IsUnder(inModule, "pkgs/utils") {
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
