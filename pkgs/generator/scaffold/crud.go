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

func (crud Crud) Files() ([]models.File, error) {
	files, err := render("templates/crud", crud)
	if err != nil {
		return nil, err
	}
	files = slices.DeleteFunc(files, func(file models.File) bool {
		folder, name := path.Split(file.Path)
		isUnusedView := strings.HasPrefix(folder, "views/") && name == uploadViews && !crud.HasFiles()
		return isUnusedView || strings.HasPrefix(folder, "handlers/") && !crud.needsHandlerFile(name)
	})
	return withFormats(files, crud.Formats), nil
}

func (crud Crud) ReplaceablePaths() ([]string, error) {
	crud.Formats = []models.Format{models.HTML, models.JSON}
	files, err := render("templates/crud", crud)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	return paths, nil
}

func (crud Crud) needsHandlerFile(name string) bool {
	switch name {
	case crud.New.Filename(), crud.Edit.Filename(), crud.New.TestFilename(), crud.Edit.TestFilename():
		return crud.HTML()
	case "references.go":
		return crud.HTML() && len(crud.References) > 0
	case crud.Upload.Filename(), crud.Upload.TestFilename():
		return crud.HasFiles()
	}
	return true
}

func (crud Crud) Package() string {
	return crud.Resource.Package()
}

func (crud Crud) Type() string {
	return crud.Resource.Type()
}

func (crud Crud) Path() string {
	return "/" + crud.Resource.Collection()
}

func (crud Crud) Routers() string {
	if crud.Model.Package == "routers" {
		return "approuters"
	}
	return "routers"
}

func (crud Crud) RoutersImport() string {
	path := fmt.Sprintf("%q", crud.Module+"/routers")
	if crud.Routers() == "routers" {
		return path
	}
	return crud.Routers() + " " + path
}

func (crud Crud) Document() string {
	return crud.Model.Package + "." + crud.Model.Name
}

func (crud Crud) Item() string {
	return strings.ReplaceAll(crud.Resource.Name(), "_", " ")
}

func (crud Crud) PluralItem() string {
	return strings.ReplaceAll(crud.Resource.Collection(), "_", " ")
}

func (crud Crud) Title() string {
	return capitalized(crud.Item())
}

func (crud Crud) PluralTitle() string {
	return capitalized(crud.PluralItem())
}

func (crud Crud) Actions() []models.Action {
	actions := []models.Action{crud.List, crud.Show, crud.New, crud.Create, crud.Edit, crud.Update, crud.Delete}
	if !crud.HTML() {
		actions = []models.Action{crud.List, crud.Show, crud.Create, crud.Update, crud.Delete}
	}
	if crud.HasFiles() {
		actions = append(actions, crud.Upload)
	}
	return actions
}

func (crud Crud) HasFiles() bool {
	return crud.Model.HasFiles()
}

func (crud Crud) ShowsFiles() bool {
	return crud.Model.ShowsFiles()
}

func (crud Crud) FilesPackage() string {
	if crud.Model.Package == "files" {
		return "storedfiles"
	}
	return "files"
}

func (crud Crud) FileTestPackage() string {
	return crud.FilesPackage() + "test"
}

func (crud Crud) FilesImport() string {
	return crud.filesImport(crud.FilesPackage(), filesPath)
}

func (crud Crud) FileTestImport() string {
	return crud.filesImport(crud.FileTestPackage(), filesPath+"/filestest")
}

func (crud Crud) filesImport(name, source string) string {
	if name == path.Base(source) {
		return fmt.Sprintf("%q", source)
	}
	return fmt.Sprintf("%s %q", name, source)
}

func (crud Crud) HTML() bool {
	return formatValues{crud.Formats}.HTML()
}

func (crud Crud) JSON() bool {
	return formatValues{crud.Formats}.JSON()
}

func (crud Crud) MediaTypes() string {
	return formatValues{crud.Formats}.MediaTypes()
}

func (crud Crud) UsesForms() bool {
	return len(crud.References) > 0
}

func (crud Crud) ModelImports() []string {
	imports := []string{crud.Model.Package}
	for _, reference := range crud.References {
		imports = append(imports, reference.Package)
	}
	slices.Sort(imports)
	return slices.Compact(imports)
}

func (crud Crud) Fields() crudFields {
	return crudFields{crud: crud, fields: crud.Model.Fields}
}

func (crud Crud) Groups() []crudGroup {
	return crud.groups(crud.Model.Fields, false)
}

func (crud Crud) Columns() []crudField {
	var columns []crudField
	for _, field := range crud.Model.Fields {
		isLong := field.Kind == schema.Text || field.Kind == schema.Map || field.Kind == schema.Any
		if field.List || field.Group != nil || field.Kind == schema.File || isLong || len(columns) == maximumColumns {
			continue
		}
		columns = append(columns, crudField{Field: field, crud: crud, document: "item"})
	}
	if len(columns) == 0 {
		return []crudField{{Field: schema.Field{Name: "ID", Key: "ID"}, crud: crud, document: "item"}}
	}
	return columns
}

func (crud Crud) groups(fields []schema.Field, isOptional bool) []crudGroup {
	var found []crudGroup
	for _, field := range fields {
		if field.Group == nil {
			continue
		}
		mayBeBlank := (isOptional || field.Optional) && !field.List
		found = append(found, crudGroup{
			Name:   field.Group.Name,
			Fields: crudFields{crud: crud, fields: field.Group.Fields, isNested: true, isOptional: mayBeBlank},
		})
		found = append(found, crud.groups(field.Group.Fields, mayBeBlank)...)
	}
	return found
}

func (group crudGroup) Function() string {
	return inflect.Camel(group.Name)
}

func (fields crudFields) Details() []crudField {
	return fields.selectFields(func(field schema.Field) bool { return field.Group == nil })
}

func (fields crudFields) Sections() []crudField {
	return fields.selectFields(func(field schema.Field) bool { return field.Group != nil })
}

func (fields crudFields) Inputs() []crudField {
	return fields.selectFields(func(schema.Field) bool { return true })
}

func (fields crudFields) selectFields(isWanted func(schema.Field) bool) []crudField {
	var selected []crudField
	for _, field := range fields.fields {
		if isWanted(field) {
			selected = append(selected, crudField{Field: field, crud: fields.crud, document: "document", isNested: fields.isNested, isOptional: fields.isOptional})
		}
	}
	return selected
}

func (field crudField) Label() string {
	return inflect.Label(field.Field.Key)
}

func (field crudField) Item() string {
	return strings.ToLower(inflect.Label(inflect.Camel(inflect.Singular(strings.TrimSuffix(field.Field.Key, "Ids")))))
}

func (field crudField) Function() string {
	return inflect.Camel(field.Field.Group.Name)
}

func (field crudField) Value() string {
	value := field.document + "." + field.Field.Name
	if reference, ok := field.reference(); ok {
		return fmt.Sprintf("forms.Named(content.Names.%s, %s)", reference.Plural, value)
	}
	return value
}

func (field crudField) Path() string {
	if field.isNested {
		return fmt.Sprintf("path + %q", "."+field.Field.Key)
	}
	return fmt.Sprintf("%q", field.Field.Key)
}

func (field crudField) IsFile() bool {
	return field.Field.Kind == schema.File
}

func (field crudField) FileInput() string {
	parts := []string{"Name: " + field.Path(), fmt.Sprintf("Label: %q", field.Label())}
	if field.Field.Required && !field.isOptional {
		parts = append(parts, "Required: true")
	}
	parts = append(parts,
		fmt.Sprintf("Uploads: %q", field.crud.Path()+"/uploads"),
		fmt.Sprintf("Accepted: %s.Accepts[%s](%s)", field.crud.FilesPackage(), field.crud.Document(), field.Path()))
	return "components.FileInput{" + strings.Join(parts, ", ") + "}"
}

func (field crudField) Input() string {
	parts := []string{"Name: " + field.Path(), fmt.Sprintf("Label: %q", field.Label())}
	if kind := field.kind(); kind != "" {
		parts = append(parts, "Kind: components."+kind)
	}
	if field.Field.Required && !field.isOptional {
		parts = append(parts, "Required: true")
	}
	if reference, ok := field.reference(); ok {
		parts = append(parts, "Choices: content.Options."+reference.Plural)
	} else if field.kind() == selectKind {
		parts = append(parts, "Choices: components.YesOrNo()")
	}
	return "components.Input{" + strings.Join(parts, ", ") + "}"
}

func (field crudField) kind() string {
	switch field.Field.Kind {
	case schema.Text:
		return "LongText"
	case schema.Integer:
		return "Whole"
	case schema.Float, schema.Number:
		return "Number"
	case schema.Boolean:
		if field.Field.Optional || field.Field.List {
			return selectKind
		}
		return "Checkbox"
	case schema.Time:
		return "DateTime"
	case schema.Map, schema.Any:
		return "JSON"
	case schema.Ref:
		if _, ok := field.reference(); ok {
			return selectKind
		}
	}
	return ""
}

func (field crudField) reference() (Reference, bool) {
	index := slices.IndexFunc(field.crud.References, func(reference Reference) bool { return reference.Type == field.Field.Target })
	if field.Field.Kind != schema.Ref || index < 0 {
		return Reference{}, false
	}
	return field.crud.References[index], true
}

func (reference Reference) Function() string {
	return inflect.Camel(reference.Type) + "Label"
}

func (reference Reference) Key() string {
	return inflect.Camel(reference.Plural)
}

func capitalized(text string) string {
	return strings.ToUpper(text[:1]) + text[1:]
}
