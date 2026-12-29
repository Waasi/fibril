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

	"github.com/waasi/fibril/pkgs/generator/lockfile"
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
		described, err := request.scaffoldRoutes([]models.Action{action}, existing == nil && !request.SkipRoutes)
		if err != nil {
			return nil, err
		}
		isElsewhere := false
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

func (request Request) describe(action models.Action, field string, routed map[string]registration) (scaffold.Resource, bool, error) {
	route, isRouted := routed[field]
	if isRouted && request.Route == nil {
		request.Route = &route.Route
	}
	described := request.scaffold([]models.Action{action})
	details := &described.Actions[0]
	details.Spelling = field
	builder, err := request.builder(field)
	if err != nil {
		return described, false, err
	}
	details.Builder = builder
	details.IsSignedIn = route.IsSignedIn
	details.NeedsTest = !isRouted || !route.IsPlain || route.IsSignedIn && !request.RequiresUser
	handler, filename, err := request.implementation(builder)
	if err != nil {
		return described, false, err
	}
	isMissing := filename == "" && builder == action.Function()
	if isMissing || (request.Overwrite && filename == action.Filename()) {
		return described, false, nil
	}
	isElsewhere := filename != action.Filename()
	shared, err := request.read("handlers", "render.go")
	if err != nil {
		return described, isElsewhere, err
	}
	described.Formats = renderedFormats(handler + string(shared))
	readsModels := strings.Contains(handler, "deps.Models.")
	checksFormats := route.IsNegotiated || strings.Contains(handler, "conventions.CheckAccept(") || !readsModels
	isGenerated, err := request.isGenerated(filename)
	if err != nil {
		return described, isElsewhere, err
	}
	details.NeedsTest = details.NeedsTest || !isGenerated
	details.IsUnchecked = !checksFormats
	if readsModels {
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

func (request Request) isGenerated(filename string) (bool, error) {
	if filename == "" {
		return false, nil
	}
	lock, err := lockfile.Read(request.Root)
	if err != nil {
		return false, err
	}
	for _, name := range []string{filename, "render.go"} {
		content, err := request.read("handlers", name)
		if err != nil {
			return false, err
		}
		if content != nil && !lock.IsPristine(request.path("handlers", name), content) {
			return false, nil
		}
	}
	return true, nil
}

func (request Request) routes() (map[string]registration, error) {
	source, err := request.read("routers", "routes.go")
	if err != nil || source == nil {
		return nil, err
	}
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	found := map[string]registration{}
	for _, declaration := range file.Decls {
		if register, ok := declaration.(*ast.FuncDecl); ok && register.Name.Name == "Register" && register.Body != nil {
			request.readRoutes(register, found)
		}
	}
	return found, nil
}

func (request Request) readRoutes(register *ast.FuncDecl, found map[string]registration) {
	var groups []group
	ast.Inspect(register.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		if method.Sel.Name == "Use" {
			groups = append(groups, groupOf(register, call, method))
			return true
		}
		route, ok := routeOf(method.Sel.Name, call.Args[0])
		if !ok {
			return true
		}
		last := len(call.Args) - 1
		field, ok := request.handlerField(call.Args[last])
		if _, isKnown := found[field]; !ok || isKnown {
			return true
		}
		registered := registration{Route: route, IsPlain: isParameter(register, method.X)}
		for _, group := range groups {
			registered = registered.under(group)
		}
		found[field] = registered.behind(call.Args[1:last])
		return true
	})
}

func groupOf(register *ast.FuncDecl, call *ast.CallExpr, method *ast.SelectorExpr) group {
	isStatement := slices.ContainsFunc(register.Body.List, func(statement ast.Stmt) bool {
		expression, ok := statement.(*ast.ExprStmt)
		return ok && expression.X == call
	})
	paths, isKnown := pathsOf(call.Args[0])
	return group{paths: paths, middlewares: call.Args, isKnown: isKnown && isStatement && isParameter(register, method.X)}
}

func (registered registration) under(group group) registration {
	if !group.isKnown {
		registered.IsPlain = false
		return registered
	}
	isCovered := func(path string) bool {
		prefix, isWildcard := strings.CutSuffix(path, "/*")
		return registered.Route.IsUnder(path) || isWildcard && registered.Route.Path != prefix && registered.Route.IsUnder(prefix)
	}
	if slices.ContainsFunc(group.paths, isCovered) {
		return registered.behind(group.middlewares)
	}
	if slices.ContainsFunc(group.paths, func(path string) bool { return mayMatch(path, registered.Route.Path) }) {
		registered.IsPlain = false
	}
	return registered
}

func mayMatch(pattern, path string) bool {
	special := strings.IndexAny(pattern, "*+:?")
	return special >= 0 && (strings.HasPrefix(path, pattern[:special]) || strings.HasPrefix(pattern[:special], path))
}

func (registered registration) behind(middlewares []ast.Expr) registration {
	for _, middleware := range middlewares {
		switch middleware := middleware.(type) {
		case *ast.BasicLit, *ast.CompositeLit:
		case *ast.CallExpr:
			isNegotiate := isSelector(middleware.Fun, "conventions", "Negotiate")
			registered.IsNegotiated = registered.IsNegotiated || isNegotiate
			registered.IsPlain = registered.IsPlain && isNegotiate
		default:
			isKnown := isSelector(middleware, "Logging", "LogRequest") || isAccess(middleware)
			registered.IsPlain = registered.IsPlain && isKnown
			registered.IsSignedIn = registered.IsSignedIn || isRequireUser(middleware)
		}
	}
	return registered
}

func isSelector(expression ast.Expr, owner, name string) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != name {
		return false
	}
	switch parent := selector.X.(type) {
	case *ast.Ident:
		return parent.Name == owner
	case *ast.SelectorExpr:
		return parent.Sel.Name == owner
	}
	return false
}

func isParameter(function *ast.FuncDecl, expression ast.Expr) bool {
	receiver, ok := expression.(*ast.Ident)
	if !ok {
		return false
	}
	for _, field := range function.Type.Params.List {
		for _, name := range field.Names {
			if name.Name == receiver.Name {
				return true
			}
		}
	}
	return false
}

func routeOf(method string, argument ast.Expr) (models.Route, bool) {
	literal, ok := argument.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return models.Route{}, false
	}
	path, err := strconv.Unquote(literal.Value)
	if err != nil {
		return models.Route{}, false
	}
	route, err := models.ParseRoute(strings.ToUpper(method) + " " + path)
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
