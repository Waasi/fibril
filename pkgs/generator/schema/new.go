package schema

import (
	"fmt"
	"go/token"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func NewModel(name, collection string, specs []string) (Model, error) {
	typeName := typeNameOf(name)
	model := Model{
		Name:       typeName,
		Package:    inflect.Joined(inflect.Plural(typeName)),
		Plural:     inflect.Pascal(inflect.Plural(typeName)),
		Collection: collection,
	}
	if !identifier.MatchString(model.Name) {
		return Model{}, fmt.Errorf("%w: %q must be letters and digits, starting with a letter", ErrInvalidModel, name)
	}
	if reservedPackages[model.Package] || token.IsKeyword(model.Package) {
		return Model{}, fmt.Errorf("%w: %q is reserved, choose another name", ErrInvalidModel, name)
	}
	if collection == "" {
		model.Collection = inflect.Camel(inflect.Plural(typeName))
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

func NewUserModel(hasClerkID bool) (Model, error) {
	model, err := NewModel("user", "", nil)
	if err != nil {
		return Model{}, err
	}
	model.Fields = []Field{{Name: "Email", Key: "email", Type: "string", Kind: Email, Required: !hasClerkID, Unique: !hasClerkID}}
	if hasClerkID {
		model.Fields = append(model.Fields, Field{Name: "ClerkID", Key: "clerkId", Type: "string", Kind: String, Required: true, Unique: true})
	}
	return model, nil
}

func typeNameOf(name string) string {
	return inflect.Pascal(inflect.Canonical(inflect.Singular(name)))
}
