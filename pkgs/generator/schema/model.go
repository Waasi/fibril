package schema

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func (model Model) WithRulesOf(source []byte) Model {
	_, body, _ := strings.Cut(string(source), "\ntype "+model.Name+" struct {\n")
	body, _, _ = strings.Cut(body, "\n}")
	model.Fields = slices.Clone(model.Fields)
	for line := range strings.Lines(body) {
		declaration, tag, _ := strings.Cut(line, "`")
		tag, _, _ = strings.Cut(tag, "`")
		rules := strings.Split(reflect.StructTag(tag).Get("validate"), ",")
		if !slices.Contains(rules, "email") {
			continue
		}
		for index, field := range model.Fields {
			if field.Kind == String && !field.List && slices.Equal(strings.Fields(declaration), []string{field.Name, field.Type}) {
				model.Fields[index].Kind = Email
				model.Fields[index].Required = slices.Contains(rules, "required")
			}
		}
	}
	return model
}

func (model Model) Subdocuments() []Subdocument {
	return subdocuments(model.Fields)
}

func (model Model) Indexes() []string {
	var paths []string
	for _, reference := range model.References() {
		paths = append(paths, reference.Path)
	}
	return paths
}

func (model Model) UniqueIndexes() []string {
	var keys []string
	for _, field := range model.Fields {
		if field.Unique {
			keys = append(keys, field.Key)
		}
	}
	return keys
}

func (model Model) References() []Reference {
	return references(model.Fields, "")
}

func (model Model) Uses(prefix string) bool {
	return uses(model.Fields, prefix)
}

func (field Field) Tag() string {
	stored := field.Key
	if field.Optional || field.List || field.Kind == Map {
		stored += ",omitempty"
	}
	tag := fmt.Sprintf(`json:"%s" bson:"%s"`, field.Key, stored)
	var rules []string
	if field.Required {
		rules = append(rules, "required")
		if field.List || field.Kind == Map {
			rules = append(rules, "min=1")
		}
	}
	if field.Kind == Email {
		if !field.Required {
			rules = append(rules, "omitempty")
		}
		rules = append(rules, "email")
	}
	if field.List && field.Group != nil {
		if !field.Required {
			rules = append(rules, "omitempty")
		}
		rules = append(rules, "dive")
	}
	if len(rules) > 0 {
		tag += fmt.Sprintf(` validate:"%s"`, strings.Join(rules, ","))
	}
	return "`" + tag + "`"
}

func (field Field) IsPointer() bool {
	return strings.HasPrefix(field.Type, "*")
}

func (field Field) Element() string {
	return strings.TrimPrefix(strings.TrimPrefix(field.Type, "[]"), "*")
}

func (model Model) checkNames() error {
	taken := map[string]bool{inflect.Camel(model.Name): true, "store": true}
	for _, group := range model.Subdocuments() {
		name := inflect.Camel(group.Name)
		if taken[name] {
			return fmt.Errorf("%w: two types would be called %s, rename a field", ErrInvalidModel, group.Name)
		}
		taken[name] = true
	}
	return nil
}

func subdocuments(fields []Field) []Subdocument {
	var found []Subdocument
	for _, field := range fields {
		if field.Group != nil {
			found = append(found, *field.Group)
			found = append(found, subdocuments(field.Group.Fields)...)
		}
	}
	return found
}

func references(fields []Field, prefix string) []Reference {
	var found []Reference
	for _, field := range fields {
		switch {
		case field.Kind == Ref:
			found = append(found, Reference{Target: field.Target, Path: prefix + field.Key})
		case field.Group != nil:
			found = append(found, references(field.Group.Fields, prefix+field.Key+".")...)
		}
	}
	return found
}

func uses(fields []Field, prefix string) bool {
	for _, field := range fields {
		if strings.HasPrefix(field.Element(), prefix) || (field.Group != nil && uses(field.Group.Fields, prefix)) {
			return true
		}
	}
	return false
}
