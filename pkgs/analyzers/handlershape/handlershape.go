package handlershape

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok || !current.IsResourceIn(current.Folder) || suffixes[current.Folder] == "" {
		return nil, err
	}
	suffix := suffixes[current.Folder]
	named, fields := location.FindStruct(pass.Pkg, current.Resource+suffix)
	if named == nil {
		location.Report(pass, "types.go must define the struct <Resource>%s for %s/%s, with one fiber.Handler field per action.", suffix, current.Folder, current.Resource)
		return nil, nil
	}
	found := shape{named: named, fields: fields}
	found.checkFields(pass)
	found.checkConstructor(pass)
	return nil, nil
}

func (shape shape) checkFields(pass *analysis.Pass) {
	for field := range shape.fields.Fields() {
		if !location.IsFiberHandler(field.Type()) {
			pass.Reportf(field.Pos(), "%s.%s must be a fiber.Handler. Reach dependencies through types.Deps in the action instead.", shape.name(), field.Name())
		}
	}
}

func (shape shape) checkConstructor(pass *analysis.Pass) {
	declaration := findNew(pass)
	if declaration == nil {
		location.Report(pass, "new.go must define New(deps types.Deps) %s.", shape.name())
		return
	}
	if !shape.isReturnedBy(pass, declaration) {
		pass.ReportRangef(declaration.Name, "New must return %s as a value.", shape.name())
		return
	}
	literals := 0
	ast.Inspect(declaration.Body, func(node ast.Node) bool {
		if literal, ok := node.(*ast.CompositeLit); ok && types.Identical(pass.TypesInfo.TypeOf(literal), shape.named) {
			literals++
			shape.checkLiteral(pass, literal)
		}
		return true
	})
	if literals == 0 {
		pass.ReportRangef(declaration.Name, "New must return %s{...} with every field set.", shape.name())
	}
}

func (shape shape) isReturnedBy(pass *analysis.Pass, declaration *ast.FuncDecl) bool {
	results := pass.TypesInfo.Defs[declaration.Name].Type().(*types.Signature).Results()
	return results.Len() == 1 && types.Identical(results.At(0).Type(), shape.named)
}

func (shape shape) checkLiteral(pass *analysis.Pass, literal *ast.CompositeLit) {
	set := map[string]bool{}
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		if key, ok := pair.Key.(*ast.Ident); ok {
			set[key.Name] = true
		}
	}
	var missing []string
	for field := range shape.fields.Fields() {
		if !set[field.Name()] {
			missing = append(missing, field.Name())
		}
	}
	if len(missing) > 0 {
		pass.ReportRangef(literal, "Set every field of %s. Missing: %s.", shape.name(), strings.Join(missing, ", "))
	}
}

func (shape shape) name() string {
	return shape.named.Obj().Name()
}

func findNew(pass *analysis.Pass) *ast.FuncDecl {
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && function.Name.Name == "New" {
				return function
			}
		}
	}
	return nil
}
