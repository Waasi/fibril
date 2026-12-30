package storageimports

import (
	"slices"
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || !checkedFolders[current.Folder] {
		return nil, err
	}
	for _, file := range pass.Files {
		if location.IsTestFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if path, err := strconv.Unquote(spec.Path.Value); err == nil && isProvider(path) {
				pass.ReportRangef(spec, "%s", message)
			}
		}
	}
	return nil, nil
}

func isProvider(path string) bool {
	return slices.ContainsFunc(providers, func(provider string) bool { return location.IsUnder(path, provider) })
}
