package resource

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/utils/inflect"
	"github.com/waasi/fibril/pkgs/utils/testfiles"
)

func (request Request) actionFiles(existing []string) ([]models.File, error) {
	routed, err := request.routes()
	if err != nil {
		return nil, err
	}
	tests, err := testfiles.Tests(filepath.Join(request.Root, request.path("handlers", "*_test.go")))
	if err != nil {
		return nil, err
	}
	var files []models.File
	for _, action := range request.Actions {
		field, exists := existingField(existing, action)
		described, isElsewhere := request.scaffold([]models.Action{action}), false
		if exists {
			if described, isElsewhere, err = request.describe(action, field, routed); err != nil {
				return nil, err
			}
		}
		rendered, err := described.ActionFiles()
		if err != nil {
			return nil, err
		}
		hasTest := slices.ContainsFunc(tests, func(name string) bool { return inflect.Mentions(name, field) })
		files = append(files, slices.DeleteFunc(rendered, func(file models.File) bool {
			if strings.HasSuffix(file.Path, "_test.go") {
				return hasTest && !request.hasFile(file.Path)
			}
			return isElsewhere
		})...)
	}
	return files, nil
}

func existingField(existing []string, action models.Action) (string, bool) {
	index := slices.IndexFunc(existing, func(field string) bool { return strings.EqualFold(field, action.Field()) })
	if index < 0 {
		return action.Field(), false
	}
	return existing[index], true
}

func (request Request) describe(action models.Action, field string, routed map[string]models.Route) (scaffold.Resource, bool, error) {
	route, isRouted := routed[field]
	if isRouted && request.Route == nil {
		request.Route = &route
	}
	described := request.scaffold([]models.Action{action})
	details := &described.Actions[0]
	details.Spelling = field
	builder, err := request.builder(field)
	if err != nil {
		return described, false, err
	}
	details.Builder = builder
	handler, filename, err := request.implementation(builder)
	isElsewhere := filename != action.Filename()
	if filename == "" {
		isElsewhere = builder != action.Function()
	}
	if err != nil || (request.Overwrite && !isElsewhere) {
		return described, isElsewhere, err
	}
	shared, err := request.read("handlers", "render.go")
	if err != nil {
		return described, isElsewhere, err
	}
	described.Formats = renderedFormats(handler + string(shared))
	isRendered := len(described.Formats) > 0 && (strings.Contains(handler, "conventions.Render(") || strings.Contains(handler, "renderForm("))
	hasKnownAnswer := isRendered || strings.Contains(handler, "StatusNoContent")
	details.NeedsTest = !hasKnownAnswer || (!isRouted && request.Route == nil)
	if strings.Contains(handler, "deps.Models.") {
		details.Status = statusWithoutRecords(details.Route)
	}
	return described, isElsewhere, nil
}

func (request Request) builder(field string) (string, error) {
	constructor, err := request.read("handlers", "new.go")
	if err != nil {
		return "", err
	}
	return builderOf(constructor, request.handlerType(), field)
}

func (request Request) implementation(name string) (source, filename string, err error) {
	paths, err := filepath.Glob(filepath.Join(request.Root, request.path("handlers", "*.go")))
	if err != nil {
		return "", "", err
	}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			return "", "", err
		}
		body, err := functionIn(source, name)
		if err != nil {
			return "", "", err
		}
		if body != "" {
			return body, filepath.Base(path), nil
		}
	}
	return "", "", nil
}

func builderOf(source []byte, typeName, field string) (string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	literal := findLiteral(file, typeName)
	if literal == nil {
		return "", nil
	}
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := pair.Key.(*ast.Ident); !ok || key.Name != field {
			continue
		}
		if call, ok := pair.Value.(*ast.CallExpr); ok {
			if function, ok := call.Fun.(*ast.Ident); ok {
				return function.Name, nil
			}
		}
	}
	return "", nil
}

func functionIn(source []byte, name string) (string, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	for _, declaration := range file.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && function.Name.Name == name {
			return string(source[files.Position(function.Pos()).Offset:files.Position(function.End()).Offset]), nil
		}
	}
	return "", nil
}

func (request Request) routes() (map[string]models.Route, error) {
	source, err := request.read("routers", "routes.go")
	if err != nil || source == nil {
		return nil, err
	}
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	found := map[string]models.Route{}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		route, ok := routeOf(call)
		if !ok {
			return true
		}
		for _, argument := range call.Args[1:] {
			if field, ok := request.handlerField(argument); ok {
				if _, isKnown := found[field]; !isKnown {
					found[field] = route
				}
			}
		}
		return true
	})
	return found, nil
}

func routeOf(call *ast.CallExpr) (models.Route, bool) {
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) < 2 {
		return models.Route{}, false
	}
	literal, ok := call.Args[0].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return models.Route{}, false
	}
	path, err := strconv.Unquote(literal.Value)
	if err != nil {
		return models.Route{}, false
	}
	route, err := models.ParseRoute(strings.ToUpper(method.Sel.Name) + " " + path)
	return route, err == nil
}

func (request Request) handlerField(argument ast.Expr) (string, bool) {
	field, ok := argument.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	owner, ok := field.X.(*ast.SelectorExpr)
	return field.Sel.Name, ok && owner.Sel.Name == request.Resource.Type()
}

func (request Request) read(folder, filename string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(request.Root, request.path(folder, filename)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

func (request Request) hasFile(path string) bool {
	_, err := os.Stat(filepath.Join(request.Root, filepath.FromSlash(path)))
	return err == nil
}

func renderedFormats(source string) []models.Format {
	return slices.DeleteFunc([]models.Format{models.HTML, models.JSON, models.XML}, func(format models.Format) bool {
		return !strings.Contains(source, "conventions."+format.Suffix()+"(")
	})
}

func statusWithoutRecords(route models.Route) int {
	switch {
	case route.HasID():
		return 404
	case route.Method != "GET":
		return 400
	}
	return 200
}
