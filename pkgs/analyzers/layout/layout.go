package layout

import (
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	module, err := location.ModulePath(pass)
	if err != nil {
		return nil, err
	}
	path, inModule := location.RelativePath(module, location.PackagePath(pass))
	if !inModule || location.IsTestMain(pass) {
		return nil, nil
	}
	if message := misplacement(pass, path); message != "" {
		location.Report(pass, "%s", message)
		return nil, nil
	}
	checkImports(pass, module, path)
	return nil, nil
}

func misplacement(pass *analysis.Pass, path string) string {
	switch {
	case location.IsExternalTest(pass):
		return ""
	case pass.Pkg.Name() != "main":
		return folderMisplacement(path)
	case !strings.HasPrefix(path, "cmd/"):
		return mainMessage
	}
	return ""
}

func folderMisplacement(path string) string {
	inPkgs, isUnderPkgs := strings.CutPrefix(path, "pkgs/")
	folder := firstFolder(inPkgs)
	switch {
	case isUnderPkgs && folder == "types":
		return typesAtRootMessage
	case isUnderPkgs && edgeFolders[folder]:
		return edgesAtRootMessage
	case isUnderPkgs, folder == "types", edgeFolders[folder]:
		return ""
	case folder == "models":
		return modelsInPkgsMessage
	case folder == "utils":
		return utilsInPkgsMessage
	}
	return codeMessage
}

func checkImports(pass *analysis.Pass, module, path string) {
	importer, ok := locate(path)
	if !ok {
		return
	}
	for _, file := range pass.Files {
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			importedPath, inModule := location.RelativePath(module, importPath)
			imported, known := locate(importedPath)
			if !inModule || !known || imported == importer {
				continue
			}
			if message := importAdvice(importer.layer, imported.layer); message != "" {
				pass.ReportRangef(spec, "%s", message)
			}
		}
	}
}

func locate(path string) (place, bool) {
	inPkgs, isUnderPkgs := strings.CutPrefix(path, "pkgs/")
	folder := firstFolder(inPkgs)
	switch {
	case isUnderPkgs && folder == "models":
		return place{modelsLayer, folder}, true
	case isUnderPkgs && folder == "utils":
		return place{utilsLayer, folder}, true
	case isUnderPkgs:
		return place{implementationLayer, folder}, true
	case folder == "types":
		return place{typesLayer, folder}, true
	case edgeFolders[folder]:
		return place{edgeLayer, folder}, true
	}
	return place{}, false
}

func importAdvice(importer, imported layer) string {
	switch {
	case importer == utilsLayer:
		return utilsMessage
	case importer == modelsLayer && imported != utilsLayer:
		return modelsMessage
	case importer == typesLayer && imported != modelsLayer:
		return typesMessage
	case importer == edgeLayer && imported == implementationLayer:
		return edgeToImplementationMessage
	case importer == implementationLayer && imported == implementationLayer:
		return implementationToImplementationMessage
	case importer == implementationLayer && imported == edgeLayer:
		return implementationToEdgeMessage
	}
	return ""
}

func firstFolder(path string) string {
	folder, _, _ := strings.Cut(path, "/")
	return folder
}
