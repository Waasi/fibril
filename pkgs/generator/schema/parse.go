package schema

import (
	"fmt"
	"strings"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func parseFields(owner string, specs []string) ([]Field, error) {
	var fields []Field
	seen := map[string]bool{}
	for _, spec := range specs {
		field, err := parseField(owner, spec)
		if err != nil {
			return nil, err
		}
		if seen[field.Name] {
			return nil, fmt.Errorf("%w: %q declares %s twice", ErrInvalidField, spec, field.Name)
		}
		seen[field.Name] = true
		fields = append(fields, field)
	}
	return fields, nil
}

func parseField(owner, spec string) (Field, error) {
	name, kind, _ := strings.Cut(spec, ":")
	if kind == "" {
		kind = "string"
	}
	field := Field{Optional: strings.HasSuffix(kind, "?"), Required: strings.HasSuffix(kind, "!")}
	if field.Optional || field.Required {
		kind = kind[:len(kind)-1]
	}
	if strings.HasSuffix(kind, "?") || strings.HasSuffix(kind, "!") {
		return Field{}, fmt.Errorf("%w: %q must end in ? (optional) or ! (required), not both", ErrInvalidField, spec)
	}
	if !identifier.MatchString(inflect.Pascal(name)) {
		return Field{}, fmt.Errorf("%w: %q must start with a name made of letters, digits and underscores", ErrInvalidField, spec)
	}
	kind, field.List = strings.CutPrefix(kind, "[]")
	var err error
	switch {
	case strings.HasPrefix(kind, "{"):
		err = field.setGroup(owner, name, kind)
	case referenceNames[strings.ToLower(kind)]:
		field.setReference(name)
	default:
		err = field.setScalar(name, kind)
	}
	if err != nil {
		return Field{}, fmt.Errorf("%w: %q %w", ErrInvalidField, spec, err)
	}
	if field.List {
		field.Type = "[]" + field.Type
	} else if field.Optional && field.Kind != Map && field.Kind != Any {
		field.Type = "*" + field.Type
	}
	return field, nil
}

func (field *Field) setScalar(name, kind string) error {
	known, ok := scalars[strings.ToLower(kind)]
	if !ok {
		hint := ""
		if strings.Contains(kind, ":") {
			hint = shellHint
		}
		return fmt.Errorf("has the unknown type %q, choose string, text, int, int32, int64, float, decimal, bool, time, id, map, any, image, audio, video, file, ref or {...}%s", kind, hint)
	}
	field.Name, field.Key = inflect.Pascal(name), inflect.Camel(name)
	field.Kind, field.Type = known.kind, known.name
	if known.kind == File {
		field.Files = strings.ToLower(kind)
	}
	return nil
}

func (field *Field) setReference(name string) {
	base := strings.TrimSuffix(inflect.Snake(name), "_id")
	suffix := "_id"
	if field.List {
		base, suffix = strings.TrimSuffix(inflect.Singular(base), "_id"), "_ids"
	}
	field.Name, field.Key = inflect.Pascal(base+suffix), inflect.Camel(base+suffix)
	field.Kind, field.Type, field.Target = Ref, "data.ID", typeNameOf(base)
}

func (field *Field) setGroup(owner, name, kind string) error {
	inside, closed := strings.CutSuffix(kind[1:], "}")
	if !closed {
		return fmt.Errorf("must end with }%s", shellHint)
	}
	specs, err := splitFields(inside)
	if err != nil {
		return err
	}
	base := name
	if field.List {
		base = inflect.Singular(name)
	}
	group := Subdocument{Name: owner + inflect.Pascal(base)}
	if group.Fields, err = parseFields(group.Name, specs); err != nil {
		return err
	}
	field.Name, field.Key = inflect.Pascal(name), inflect.Camel(name)
	field.Kind, field.Type, field.Group = Group, group.Name, &group
	return nil
}

func splitFields(text string) ([]string, error) {
	var specs []string
	depth, start := 0, 0
	for index, char := range text + "," {
		switch {
		case char == '{':
			depth++
		case char == '}':
			depth--
		case char == ',' && depth == 0:
			spec := strings.TrimSpace(text[start:index])
			if spec == "" {
				return nil, fmt.Errorf("has an empty field in its subdocument")
			}
			specs = append(specs, spec)
			start = index + 1
		}
		if depth < 0 {
			break
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("has unbalanced braces")
	}
	return specs, nil
}
