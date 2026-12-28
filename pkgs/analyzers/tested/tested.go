package tested

import (
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/fibril/pkgs/utils/inflect"
	"github.com/waasi/fibril/pkgs/utils/testfiles"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || !current.IsResourceIn("handlers") {
		return nil, err
	}
	named, fields := location.FindStruct(pass.Pkg, current.Resource+"Handler")
	if named == nil {
		return nil, nil
	}
	names, err := testfiles.Tests(filepath.Join(filepath.Dir(pass.Fset.Position(pass.Files[0].Package).Filename), "*_test.go"))
	if err != nil {
		return nil, err
	}
	var untested, commands []string
	for action := range fields.Fields() {
		if !slices.ContainsFunc(names, func(name string) bool { return inflect.Mentions(name, action.Name()) }) {
			untested = append(untested, action.Name())
			commands = append(commands, inflect.Snake(action.Name()))
		}
	}
	if len(untested) > 0 {
		handler := named.Obj().Name()
		location.Report(pass, "%s has no test for %s. Run fibril g handler %s %s to generate a starting test, or add Test%s yourself with conventionstest.",
			handler, strings.Join(untested, ", "), inflect.Snake(handler[:len(handler)-len("Handler")]), strings.Join(commands, " "), untested[0])
	}
	return nil, nil
}
