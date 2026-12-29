package routed

import (
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
	"github.com/waasi/fibril/pkgs/models"
)

func (*routedFields) AFact() {}

func (fields *routedFields) String() string {
	return strings.Join(fields.Names, " ")
}

func run(pass *analysis.Pass) (any, error) {
	if isStandardLibrary(pass) {
		return nil, nil
	}
	current, ok, err := location.Of(pass)
	if err != nil || !ok || current.Folder != "routers" {
		return nil, err
	}
	used := usedFields(pass, current.Module)
	if !current.IsRoot("routers") {
		pass.ExportPackageFact(&routedFields{Names: used})
		return nil, nil
	}
	for _, exported := range pass.AllPackageFacts() {
		if fact, ok := exported.Fact.(*routedFields); ok {
			used = append(used, fact.Names...)
		}
	}
	reportUnrouted(pass, current.Module, used)
	return nil, nil
}

func isStandardLibrary(pass *analysis.Pass) bool {
	return pass.Module == nil || pass.Module.Path == ""
}

func usedFields(pass *analysis.Pass, module string) []string {
	var names []string
	for _, selection := range pass.TypesInfo.Selections {
		field, ok := selection.Obj().(*types.Var)
		if !ok || !field.IsField() {
			continue
		}
		if owner, ok := location.OfPackage(module, field.Pkg()); ok && owner.IsResourceIn("handlers") {
			names = append(names, fieldKey(owner, field))
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func reportUnrouted(pass *analysis.Pass, module string, used []string) {
	for _, imported := range pass.Pkg.Imports() {
		if imported.Path() != module+"/handlers" {
			continue
		}
		_, handlers := location.FindStruct(imported, "Handlers")
		if handlers == nil {
			return
		}
		for resource := range handlers.Fields() {
			reportResource(pass, module, resource, used, hasModels(module, imported))
		}
	}
}

func hasModels(module string, handlers *types.Package) bool {
	for _, imported := range handlers.Imports() {
		if imported.Path() == module+"/types" {
			return imported.Scope().Lookup("Models") != nil
		}
	}
	return false
}

func reportResource(pass *analysis.Pass, module string, resource *types.Var, used []string, hasModels bool) {
	named, ok := types.Unalias(resource.Type()).(*types.Named)
	if !ok {
		return
	}
	owner, ok := location.OfPackage(module, named.Obj().Pkg())
	fields, isStruct := named.Underlying().(*types.Struct)
	if !ok || !isStruct || !owner.IsResourceIn("handlers") {
		return
	}
	for field := range fields.Fields() {
		if !slices.Contains(used, fieldKey(owner, field)) {
			location.Report(pass, "%s.%s has no route. Add to routers/%s/routes.go: %s",
				named.Obj().Name(), field.Name(), owner.Resource, suggestRoute(resource.Name(), field.Name(), accessIn(pass, module), hasModels))
		}
	}
}

func accessIn(pass *analysis.Pass, module string) string {
	if location.HasRequireUser(module, pass.Pkg) {
		return "router.middlewares.Authentication.RequireUser"
	}
	return "conventions.Public"
}

func suggestRoute(resourceName, fieldName, access string, hasModels bool) string {
	parse := models.ParseResource
	if hasModels {
		parse = models.ParseModelResource
	}
	resource, err := parse(resourceName)
	if err == nil {
		if action, err := models.ParseAction(resource, fieldName); err == nil {
			return action.Route().Line(resource, action, access)
		}
	}
	return "app.Get(\"/" + strings.ToLower(resourceName) + "\", " + access + ", router.handlers." + resourceName + "." + fieldName + ")"
}

func fieldKey(owner location.Location, field *types.Var) string {
	return owner.Resource + "." + field.Name()
}
