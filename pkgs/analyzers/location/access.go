package location

import (
	"go/types"
	"slices"
)

func HasRequireUser(module string, pkg *types.Package) bool {
	return asksForUser(module, pkg, map[*types.Package]bool{})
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
