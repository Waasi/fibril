package fiberimports

import (
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/utils"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || allowedFolders[current.Folder] || isConventions(current) {
		return nil, err
	}
	for _, file := range pass.Files {
		if utils.IsTestFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if path, err := strconv.Unquote(spec.Path.Value); err == nil && utils.IsUnder(path, fiberPath) {
				pass.ReportRangef(spec, "%s", message)
			}
		}
	}
	return nil, nil
}

func isConventions(current location.Location) bool {
	return current.Module == conventionsModule && current.Folder == "pkgs" && current.Resource == "conventions"
}
