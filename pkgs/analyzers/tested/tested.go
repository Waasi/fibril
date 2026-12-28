package tested

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/fibril/pkgs/utils/inflect"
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
	names, err := testNames(filepath.Dir(pass.Fset.Position(pass.Files[0].Package).Filename))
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

func testNames(folder string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(folder, "*_test.go"))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, path := range paths {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && strings.HasPrefix(function.Name.Name, "Test") {
				names = append(names, function.Name.Name)
			}
		}
	}
	return names, nil
}
