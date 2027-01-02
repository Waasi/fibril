package schema

import (
	"cmp"
	"fmt"
	"go/scanner"
	"go/token"
	"reflect"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func (model Model) WithRulesOf(source []byte) Model {
	declared := tagsOf(source, model.Name)
	model.Fields = withFileRules(source, model.Name, model.Fields)
	model.hidesFiles = !model.ShowsFiles() && declaresFiles(source)
	for index, field := range model.Fields {
		rules := strings.Split(declared[field.Name+" "+field.Type].Get("validate"), ",")
		if field.Kind == String && !field.List && slices.Contains(rules, "email") {
			model.Fields[index].Kind = Email
			model.Fields[index].Required = slices.Contains(rules, "required")
		}
	}
	return model
}

func (model Model) HasFiles() bool {
	return model.ShowsFiles() || model.hidesFiles
}

func (model Model) ShowsFiles() bool {
	return model.Uses("data.File")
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
	if field.Kind == File {
		tag += fmt.Sprintf(` file:"%s"`, field.Files)
	}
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

func (field Field) Media() string {
	media, _, _ := strings.Cut(field.Files, ",")
	return media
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

func tagsOf(source []byte, typeName string) map[string]reflect.StructTag {
	_, body, _ := strings.Cut(string(source), "\ntype "+typeName+" struct {\n")
	body, _, _ = strings.Cut(body, "\n}")
	tags := map[string]reflect.StructTag{}
	for line := range strings.Lines(body) {
		declaration, tag, _ := strings.Cut(line, "`")
		tag, _, _ = strings.Cut(tag, "`")
		tags[strings.Join(strings.Fields(declaration), " ")] = reflect.StructTag(tag)
	}
	return tags
}

func declaresFiles(source []byte) bool {
	var lexer scanner.Scanner
	lexer.Init(token.NewFileSet().AddFile("", -1, len(source)), source, nil, 0)
	types := map[string]bool{}
	var selected, previous string
	for {
		_, kind, text := lexer.Scan()
		if kind == token.EOF {
			return false
		}
		if fileType, isKnown := fileTypes[text]; isKnown && kind == token.STRING {
			types[cmp.Or(previous, fileType.source)+"."+fileType.name] = true
		}
		if kind == token.IDENT && types[selected+text] {
			return true
		}
		switch kind {
		case token.IDENT:
			previous = text
		case token.PERIOD:
			selected = previous + "."
			continue
		default:
			previous = ""
		}
		selected = ""
	}
}

func withFileRules(source []byte, typeName string, fields []Field) []Field {
	declared := tagsOf(source, typeName)
	fields = slices.Clone(fields)
	for index, field := range fields {
		if field.Group != nil {
			group := *field.Group
			group.Fields = withFileRules(source, group.Name, group.Fields)
			fields[index].Group = &group
		}
		if rules := declared[field.Name+" "+field.Type].Get("file"); field.Kind == File && rules != "" {
			fields[index].Files = rules
		}
	}
	return fields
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
