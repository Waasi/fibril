package resource

import (
	"bytes"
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
		described, err := request.describe(action, routed, slices.Contains(existing, action.Field()))
		if err != nil {
			return nil, err
		}
		rendered, err := described.ActionFiles()
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(tests, func(name string) bool { return inflect.Mentions(name, action.Field()) }) {
			rendered = slices.DeleteFunc(rendered, func(file models.File) bool {
				return strings.HasSuffix(file.Path, "_test.go") && !request.hasFile(file.Path)
			})
		}
		files = append(files, rendered...)
	}
	return files, nil
}

func (request Request) describe(action models.Action, routed map[string]models.Route, exists bool) (scaffold.Resource, error) {
	if route, ok := routed[action.Field()]; ok && exists && request.Route == nil {
		request.Route = &route
	}
	described := request.scaffold([]models.Action{action})
	if !exists || request.Overwrite {
		return described, nil
	}
	handler, err := request.read("handlers", action.Filename())
	if err != nil || handler == nil {
		return described, err
	}
	shared, err := request.read("handlers", "render.go")
	if err != nil {
		return described, err
	}
	described.Formats = renderedFormats(append(slices.Clone(handler), shared...))
	if bytes.Contains(handler, []byte("deps.Models.")) {
		described.Actions[0].Status = statusWithoutRecords(described.Actions[0].Route)
	}
	return described, nil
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

func renderedFormats(source []byte) []models.Format {
	return slices.DeleteFunc([]models.Format{models.HTML, models.JSON, models.XML}, func(format models.Format) bool {
		return !bytes.Contains(source, []byte("conventions."+format.Suffix()+"("))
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
