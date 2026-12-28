package location

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
)

func ModulePath(pass *analysis.Pass) (string, error) {
	if pass.Module == nil || pass.Module.Path == "" {
		return "", ErrNoModule
	}
	return pass.Module.Path, nil
}

func PackagePath(pass *analysis.Pass) string {
	if IsExternalTest(pass) {
		return strings.TrimSuffix(pass.Pkg.Path(), "_test")
	}
	return pass.Pkg.Path()
}

func RelativePath(module, path string) (string, bool) {
	if path == module {
		return "", true
	}
	return strings.CutPrefix(path, module+"/")
}

func IsUnder(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, folder+"/")
}

func IsExternalTest(pass *analysis.Pass) bool {
	return strings.HasSuffix(pass.Pkg.Name(), "_test") && strings.HasSuffix(pass.Pkg.Path(), "_test")
}

func IsTestMain(pass *analysis.Pass) bool {
	return pass.Pkg.Name() == "main" && strings.HasSuffix(pass.Pkg.Path(), ".test")
}

func IsTestFile(pass *analysis.Pass, file *ast.File) bool {
	return strings.HasSuffix(pass.Fset.PositionFor(file.Package, false).Filename, "_test.go")
}
