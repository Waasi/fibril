package location

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func HasRequireUser(module string, pkg *types.Package) bool {
	return asksForUser(module, pkg, map[*types.Package]bool{})
}

func DeclaresRequireUser(root, module string) (bool, error) {
	files, err := parseFolder(filepath.Join(root, "middlewares"))
	if err != nil {
		return false, err
	}
	for _, file := range files {
		for _, field := range fieldsOf(file, "Middlewares") {
			if inline, ok := field.Type.(*ast.StructType); ok && slices.ContainsFunc(inline.Fields.List, isRequireUser) {
				return true, nil
			}
			kind, ok := field.Type.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			folder, ok := RelativePath(module, importOf(file, kind.X))
			if !ok {
				continue
			}
			declared, err := parseFolder(filepath.Join(root, filepath.FromSlash(folder)))
			if err != nil {
				return false, err
			}
			if slices.ContainsFunc(declared, func(file *ast.File) bool {
				return slices.ContainsFunc(fieldsOf(file, kind.Sel.Name), isRequireUser)
			}) {
				return true, nil
			}
		}
	}
	return false, nil
}

func parseFolder(folder string) ([]*ast.File, error) {
	names, err := filepath.Glob(filepath.Join(folder, "*.go"))
	if err != nil {
		return nil, err
	}
	files := make([]*ast.File, 0, len(names))
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

func fieldsOf(file *ast.File, name string) []*ast.Field {
	for _, declaration := range file.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range general.Specs {
			declared, ok := spec.(*ast.TypeSpec)
			if !ok || declared.Name.Name != name {
				continue
			}
			if structure, ok := declared.Type.(*ast.StructType); ok {
				return structure.Fields.List
			}
		}
	}
	return nil
}

func importOf(file *ast.File, owner ast.Expr) string {
	name, ok := owner.(*ast.Ident)
	if !ok {
		return ""
	}
	for _, imported := range file.Imports {
		target := strings.Trim(imported.Path.Value, "\"`")
		if imported.Name != nil && imported.Name.Name == name.Name || imported.Name == nil && path.Base(target) == name.Name {
			return target
		}
	}
	return ""
}

func isRequireUser(field *ast.Field) bool {
	kind, ok := field.Type.(*ast.SelectorExpr)
	return ok && kind.Sel.Name == "Handler" && slices.ContainsFunc(field.Names, func(name *ast.Ident) bool { return name.Name == RequireUser })
}

func asksForUser(module string, pkg *types.Package, seen map[*types.Package]bool) bool {
	if seen[pkg] {
		return false
	}
	seen[pkg] = true
	if pkg.Path() == module+"/middlewares" {
		_, middlewares := FindStruct(pkg, "Middlewares")
		return middlewares != nil && slices.ContainsFunc(slices.Collect(middlewares.Fields()), providesRequireUser)
	}
	return slices.ContainsFunc(pkg.Imports(), func(imported *types.Package) bool {
		_, isInModule := RelativePath(module, imported.Path())
		return isInModule && asksForUser(module, imported, seen)
	})
}

func providesRequireUser(middleware *types.Var) bool {
	fields, ok := middleware.Type().Underlying().(*types.Struct)
	return ok && slices.ContainsFunc(slices.Collect(fields.Fields()), func(field *types.Var) bool {
		return field.Name() == RequireUser && IsFiberHandler(field.Type())
	})
}
