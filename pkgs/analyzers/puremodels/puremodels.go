package puremodels

import (
	"slices"
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || current.Folder != "pkgs" || !location.IsUnder(current.Resource, "models") {
		return nil, err
	}
	for _, file := range pass.Files {
		if location.IsTestFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if path, err := strconv.Unquote(spec.Path.Value); err == nil && isDatabase(path) {
				pass.ReportRangef(spec, "%s", message)
			}
		}
	}
	return nil, nil
}

func isDatabase(path string) bool {
	return slices.ContainsFunc(databases, func(database string) bool { return location.IsUnder(path, database) })
}
