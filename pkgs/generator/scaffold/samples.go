package scaffold

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func WithoutTests(files []models.File) []models.File {
	return slices.DeleteFunc(slices.Clone(files), func(file models.File) bool {
		folder := path.Dir(file.Path)
		isSample := strings.HasPrefix(folder, "pkgs/models/") && path.Base(folder) == path.Base(path.Dir(folder))+"test"
		return isSample || strings.HasSuffix(file.Path, "_test.go")
	})
}

func (model Model) SampleFiles() ([]models.File, error) {
	return render("templates/sample", model)
}

func (model Model) Sample() string {
	return model.Package + "." + model.Name + sampleFields(model.Package, model.Fields)
}

func (model Model) Required() []change {
	return model.changes(model.Fields, "document.", "", func(field schema.Field) string {
		if !field.Required {
			return ""
		}
		return model.zero(field)
	})
}

func (model Model) Invalid() []change {
	return model.changes(model.Fields, "document.", "", func(field schema.Field) string {
		wrong := map[schema.Kind]string{schema.ID: `data.ID("nope")`, schema.Ref: `data.ID("nope")`, schema.Email: `"nope"`, schema.Number: `datatest.Decimal(strings.Repeat("9", 40))`}[field.Kind]
		if wrong == "" {
			return ""
		}
		return wrapped(field, field.Type, wrong)
	})
}

func (model Model) SampleUses(name string) bool {
	return strings.Contains(model.Sample(), name)
}

func (model Model) UsesInChanges(name string, changes []change) bool {
	return slices.ContainsFunc(changes, func(change change) bool { return strings.Contains(change.Statement, name) })
}

func (model Model) changes(fields []schema.Field, target, prefix string, valueOf func(schema.Field) string) []change {
	var found []change
	for _, field := range fields {
		place, name := target+field.Name, prefix+field.Key
		if value := valueOf(field); value != "" {
			reported := name
			if field.List && !strings.HasPrefix(value, "nil") {
				reported += "[0]"
			}
			found = append(found, change{Field: reported, Statement: place + " = " + value})
		}
		if field.Group == nil {
			continue
		}
		if field.List {
			place, name = place+"[0]", name+"[0]"
		}
		found = append(found, model.changes(field.Group.Fields, place+".", name+".", valueOf)...)
	}
	return found
}

func (model Model) zero(field schema.Field) string {
	if field.List {
		return "nil"
	}
	switch field.Kind {
	case schema.String, schema.Text, schema.Email, schema.ID, schema.Ref:
		return `""`
	case schema.Integer, schema.Float:
		return "0"
	case schema.Boolean:
		return "false"
	case schema.Map, schema.Any:
		return "nil"
	case schema.Group:
		return model.Package + "." + field.Group.Name + "{}"
	}
	return field.Type + "{}"
}

func sampleFields(folder string, fields []schema.Field) string {
	var content strings.Builder
	content.WriteString("{")
	for _, field := range fields {
		fmt.Fprintf(&content, "\n%s: %s,", field.Name, sampleValue(folder, field))
	}
	if len(fields) > 0 {
		content.WriteString("\n")
	}
	return content.String() + "}"
}

func sampleValue(folder string, field schema.Field) string {
	if field.Kind == schema.Group {
		value, name := sampleFields(folder, field.Group.Fields), folder+"."+field.Group.Name
		switch {
		case field.List:
			return "[]" + name + "{" + value + "}"
		case field.Optional:
			return "&" + name + value
		}
		return name + value
	}
	return wrapped(field, field.Type, sampleScalar(field))
}

func sampleScalar(field schema.Field) string {
	switch field.Kind {
	case schema.Integer:
		return field.Element() + "(3)"
	case schema.Float:
		return "2.5"
	case schema.Number:
		return `datatest.Decimal("12.50")`
	case schema.Boolean:
		return "true"
	case schema.Time:
		return "time.Date(2024, time.February, 29, 12, 30, 0, 0, time.UTC)"
	case schema.ID, schema.Ref:
		return `data.ID("65a000000000000000000001")`
	case schema.Email:
		return `"sample@example.com"`
	case schema.File:
		return fmt.Sprintf("datatest.File(%q, %q)", sampleFileName(field), sampleFiles[field.Media()].mediaType)
	case schema.Map:
		return fmt.Sprintf(`map[string]any{"sample": %q}`, sampleText(field))
	}
	return fmt.Sprintf("%q", sampleText(field))
}

func wrapped(field schema.Field, typeName, value string) string {
	switch {
	case field.List:
		return typeName + "{" + value + "}"
	case field.IsPointer():
		return "new(" + value + ")"
	}
	return value
}

func sampleFileName(field schema.Field) string {
	return field.Key + sampleFiles[field.Media()].ending
}

func sampleText(field schema.Field) string {
	return "Sample " + strings.ToLower(inflect.Label(field.Key))
}

func sampleTexts(fields []schema.Field) []string {
	var texts []string
	for _, field := range fields {
		switch {
		case field.Group != nil:
			texts = append(texts, sampleTexts(field.Group.Fields)...)
		case field.Kind == schema.String || field.Kind == schema.Text:
			texts = append(texts, sampleText(field))
		case field.Kind == schema.File:
			texts = append(texts, sampleFileName(field))
		}
	}
	return texts
}

func quoted(texts []string) string {
	arguments := make([]string, 0, len(texts))
	for _, text := range texts {
		arguments = append(arguments, fmt.Sprintf("%q", text))
	}
	return strings.Join(arguments, ", ")
}

func (crud Crud) Unsaved() string {
	sample := crud.Model.Package + "test.New()"
	if !crud.HasFiles() {
		return sample
	}
	return fmt.Sprintf("%s.Upload(t, deps.Storage, %s)", crud.FileTestPackage(), sample)
}

func (crud Crud) Unlinked(document string) string {
	if !crud.HasFiles() {
		return document
	}
	return fmt.Sprintf("%s.WithoutLinks(%s)", crud.FileTestPackage(), document)
}

func (crud Crud) FilePaths() string {
	return quoted(filePaths(crud.Model.Fields, ""))
}

func filePaths(fields []schema.Field, prefix string) []string {
	var found []string
	for _, field := range fields {
		place := prefix + field.Key
		if field.List {
			place += "[0]"
		}
		switch {
		case field.Kind == schema.File:
			found = append(found, place)
		case field.Group != nil:
			found = append(found, filePaths(field.Group.Fields, place+".")...)
		}
	}
	return found
}

func (crud Crud) ShownTexts() string {
	return quoted(append([]string{crud.Title()}, sampleTexts(crud.Model.Fields)...))
}

func (crud Crud) ListedTexts() string {
	texts := []string{crud.PluralTitle()}
	for _, column := range crud.Columns() {
		if column.Field.Kind == schema.String && column.Field.Name != "ID" {
			texts = append(texts, sampleText(column.Field))
		}
	}
	return quoted(texts)
}

func (crud Crud) RequiredField() *changedField {
	return crud.firstField(func(field schema.Field) bool { return field.Required })
}

func (crud Crud) RequiredInput() string {
	required := crud.RequiredField()
	for _, field := range crud.Model.Fields {
		if field.Key == required.Name && field.Kind == schema.File {
			return field.Key + ".key"
		}
	}
	return required.Name
}

func (crud Crud) TextField() *changedField {
	return crud.firstField(func(field schema.Field) bool { return field.Kind == schema.String || field.Kind == schema.Text })
}

func (crud Crud) FirstField() *changedField {
	return crud.firstField(func(schema.Field) bool { return true })
}

func (crud Crud) firstField(isWanted func(schema.Field) bool) *changedField {
	for _, field := range crud.Model.Fields {
		if !field.List && field.Group == nil && isWanted(field) {
			return &changedField{Name: field.Key, Label: inflect.Label(field.Key)}
		}
	}
	return nil
}
