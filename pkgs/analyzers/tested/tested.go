package tested

import (
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/fibril/pkgs/models"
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
	handler := named.Obj().Name()
	resource, hasCommand := resourceOf(handler)
	var untested, commands []string
	for action := range fields.Fields() {
		if !slices.ContainsFunc(names, func(name string) bool { return inflect.Mentions(name, action.Name()) }) {
			untested = append(untested, action.Name())
			if command, ok := commandFor(resource, action.Name()); ok {
				commands = append(commands, command)
			}
		}
	}
	switch {
	case len(untested) == 0:
	case !hasCommand || len(commands) == 0:
		location.Report(pass, "%s has no test for %s. Add Test%s with conventionstest.", handler, strings.Join(untested, ", "), untested[0])
	default:
		location.Report(pass, "%s has no test for %s. Run fibril g handler %s %s to generate a starting test, or add Test%s yourself with conventionstest.",
			handler, strings.Join(untested, ", "), resource.Name(), strings.Join(commands, " "), untested[0])
	}
	return nil, nil
}

func resourceOf(handler string) (models.Resource, bool) {
	name := strings.TrimSuffix(handler, "Handler")
	resource, err := models.ParseModelResource(inflect.Snake(name))
	if err != nil || resource.Type() != name {
		resource, err = models.ParseResource(inflect.Snake(name))
	}
	return resource, err == nil && resource.Type() == name
}

func commandFor(resource models.Resource, field string) (string, bool) {
	action, err := models.ParseAction(resource, inflect.Snake(field))
	return action.Name(), err == nil && strings.EqualFold(action.Field(), field)
}
