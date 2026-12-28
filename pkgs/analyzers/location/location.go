package location

import (
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/waasi-stack/golint-rules/pkgs/utils"
)

func Of(pass *analysis.Pass) (Location, bool, error) {
	module, err := utils.ModulePath(pass)
	if err != nil {
		return Location{}, false, err
	}
	path, inModule := utils.RelativePath(module, pass.Pkg.Path())
	if !inModule || utils.IsTestMain(pass) || utils.IsExternalTest(pass) {
		return Location{}, false, nil
	}
	return split(module, path), true, nil
}

func OfPackage(module string, pkg *types.Package) (Location, bool) {
	if pkg == nil {
		return Location{}, false
	}
	path, inModule := utils.RelativePath(module, pkg.Path())
	return split(module, path), inModule
}

func (location Location) IsRoot(folder string) bool {
	return location.Folder == folder && location.Resource == ""
}

func (location Location) IsResourceIn(folder string) bool {
	return location.Folder == folder && location.Resource != "" && !strings.Contains(location.Resource, "/")
}

func FindStruct(pkg *types.Package, name string) (*types.Named, *types.Struct) {
	for _, candidate := range pkg.Scope().Names() {
		if !strings.EqualFold(candidate, name) {
			continue
		}
		if named, ok := pkg.Scope().Lookup(candidate).Type().(*types.Named); ok {
			if shape, ok := named.Underlying().(*types.Struct); ok {
				return named, shape
			}
		}
	}
	return nil, nil
}

func IsFiberHandler(candidate types.Type) bool {
	return types.TypeString(types.Unalias(candidate).Underlying(), nil) == fiberHandler
}

func Report(pass *analysis.Pass, format string, args ...any) {
	for _, file := range pass.Files {
		if !utils.IsTestFile(pass, file) {
			pass.ReportRangef(file.Name, format, args...)
			return
		}
	}
}

func split(module, path string) Location {
	folder, resource, _ := strings.Cut(path, "/")
	return Location{Module: module, Folder: folder, Resource: resource}
}
