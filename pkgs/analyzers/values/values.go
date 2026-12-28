package values

import (
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/location"
)

func run(pass *analysis.Pass) (any, error) {
	current, ok, err := location.Of(pass)
	if err != nil || !ok {
		return nil, err
	}
	named, fields := location.FindStruct(pass.Pkg, structName(current))
	if named == nil {
		return nil, nil
	}
	for field := range fields.Fields() {
		if _, isPointer := types.Unalias(field.Type()).(*types.Pointer); isPointer {
			pass.Reportf(field.Pos(), "%s.%s must be a value, not a pointer. Remove the * and return a value from its constructor.", named.Obj().Name(), field.Name())
		}
	}
	return nil, nil
}

func structName(current location.Location) string {
	if current.IsRoot(current.Folder) {
		return rootStructs[current.Folder]
	}
	if suffix := resourceSuffixes[current.Folder]; suffix != "" {
		return current.Resource + suffix
	}
	return ""
}
