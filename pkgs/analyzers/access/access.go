package access

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func (*publicRoutes) AFact() {}

func (routes *publicRoutes) String() string {
	return strings.Join(routes.Writes, " ")
}

func run(pass *analysis.Pass) (any, error) {
	if pass.Module == nil || pass.Module.Path == "" {
		return nil, nil
	}
	current, ok, err := location.Of(pass)
	if err != nil || !ok || (current.Folder != "routers" && current.Folder != "cmd") {
		return nil, err
	}
	root, listed, err := readConfig(pass)
	if err != nil {
		return nil, err
	}
	hasUsers := location.HasRequireUser(current.Module, pass.Pkg)
	if !hasUsers && current.Folder == "cmd" && root != "" {
		if hasUsers, err = location.DeclaresRequireUser(root, current.Module); err != nil {
			return nil, err
		}
	}
	found := &inspector{
		pass: pass, current: current, listed: listed, hasUsers: hasUsers,
		values: map[types.Object][]ast.Expr{}, groups: map[types.Object]*ast.CallExpr{},
	}
	for _, file := range pass.Files {
		if !location.IsTestFile(pass, file) {
			found.collect(file)
		}
	}
	found.cover()
	for _, registered := range found.calls {
		found.check(registered)
	}
	if current.Folder == "routers" && len(found.writes) > 0 {
		pass.ExportPackageFact(&publicRoutes{Writes: found.writes})
	}
	if current.IsRoot("routers") {
		found.reportUnused()
	}
	return nil, nil
}

func (found *inspector) reportUnused() {
	used := found.writes
	for _, exported := range found.pass.AllPackageFacts() {
		if fact, ok := exported.Fact.(*publicRoutes); ok {
			used = append(used, fact.Writes...)
		}
	}
	for _, entry := range found.listed {
		if !slices.Contains(used, entry) {
			location.Report(found.pass, "No public route uses %q. Remove it from publicWrites in %s, or write it like POST /webhooks.", entry, configFile)
		}
	}
}

func (found *inspector) collect(file *ast.File) {
	var parents []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			parents = parents[:len(parents)-1]
			return true
		}
		parents = append(parents, node)
		switch node := node.(type) {
		case *ast.AssignStmt:
			found.assign(node.Lhs, node.Rhs)
		case *ast.ValueSpec:
			for index, name := range node.Names {
				if index < len(node.Values) {
					found.values[found.pass.TypesInfo.Defs[name]] = append(found.values[found.pass.TypesInfo.Defs[name]], node.Values[index])
				}
			}
		case *ast.CallExpr:
			if method := found.method(node); method != nil {
				found.calls = append(found.calls, registration{call: node, method: method, until: until(parents)})
				found.bindGroup(node, method)
			}
		}
		return true
	})
}

func (found *inspector) assign(targets, values []ast.Expr) {
	for index, target := range targets {
		name, ok := target.(*ast.Ident)
		if !ok {
			continue
		}
		var value ast.Expr
		if len(values) == len(targets) {
			value = values[index]
		}
		object := found.pass.TypesInfo.ObjectOf(name)
		if object != nil && found.pass.TypesInfo.Defs[name] == nil {
			found.values[object] = append(found.values[object], nil)
		}
		found.values[object] = append(found.values[object], value)
	}
}

func (found *inspector) bindGroup(call *ast.CallExpr, method *ast.SelectorExpr) {
	if method.Sel.Name != "Route" || len(call.Args) < 2 {
		return
	}
	register, ok := ast.Unparen(call.Args[1]).(*ast.FuncLit)
	if !ok || len(register.Type.Params.List) != 1 || len(register.Type.Params.List[0].Names) != 1 {
		return
	}
	found.groups[found.pass.TypesInfo.Defs[register.Type.Params.List[0].Names[0]]] = call
}

func (found *inspector) method(call *ast.CallExpr) *ast.SelectorExpr {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	method, ok := found.pass.TypesInfo.ObjectOf(selector.Sel).(*types.Func)
	if !ok || method.Pkg() == nil || method.Pkg().Path() != fiberPath || method.Signature().Recv() == nil {
		return nil
	}
	receiver := method.Signature().Recv().Type()
	if pointer, ok := receiver.(*types.Pointer); ok {
		receiver = pointer.Elem()
	}
	if named, ok := types.Unalias(receiver).(*types.Named); !ok || !registrars[named.Obj().Name()] {
		return nil
	}
	return selector
}

func until(parents []ast.Node) token.Pos {
	for index := len(parents) - 1; index >= 0; index-- {
		switch parent := parents[index].(type) {
		case *ast.DeferStmt, *ast.GoStmt:
			return token.NoPos
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			return parent.End()
		}
	}
	return token.NoPos
}
