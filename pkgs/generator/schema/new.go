package schema

import (
	"fmt"
	"go/token"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func NewModel(name, collection string, specs []string) (Model, error) {
	singular := inflect.Singular(name)
	model := Model{
		Name:       inflect.Pascal(singular),
		Package:    inflect.Joined(inflect.Plural(singular)),
		Plural:     inflect.Pascal(inflect.Plural(singular)),
		Collection: collection,
	}
	if !identifier.MatchString(model.Name) {
		return Model{}, fmt.Errorf("%w: %q must be letters and digits, starting with a letter", ErrInvalidModel, name)
	}
	if reservedPackages[model.Package] || token.IsKeyword(model.Package) {
		return Model{}, fmt.Errorf("%w: %q is reserved, choose another name", ErrInvalidModel, name)
	}
	if collection == "" {
		model.Collection = inflect.Camel(inflect.Plural(singular))
	}
	fields, err := parseFields(model.Name, specs)
	if err != nil {
		return Model{}, err
	}
	for _, field := range fields {
		if recordNames[field.Name] {
			return Model{}, fmt.Errorf("%w: every model already has %s", ErrInvalidField, field.Name)
		}
	}
	model.Fields = fields
	return model, model.checkNames()
}
