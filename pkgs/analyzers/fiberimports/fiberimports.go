package fiberimports

import (
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || allowedFolders[current.Folder] || isConventions(current) {
		return nil, err
	}
	for _, file := range pass.Files {
		if location.IsTestFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if path, err := strconv.Unquote(spec.Path.Value); err == nil && location.IsUnder(path, fiberPath) {
				pass.ReportRangef(spec, "%s", message)
			}
		}
	}
	return nil, nil
}

func isConventions(current location.Location) bool {
	return current.Module == conventionsModule && current.Folder == "pkgs" && location.IsUnder(current.Resource, "conventions")
}
