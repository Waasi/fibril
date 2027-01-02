package schema

type Kind int

type Field struct {
	Name     string
	Key      string
	Type     string
	Kind     Kind
	Optional bool
	Required bool
	List     bool
	Unique   bool
	Target   string
	Files    string
	Group    *Subdocument
}

type Subdocument struct {
	Name   string
	Fields []Field
}

type Model struct {
	Name       string
	Package    string
	Plural     string
	Collection string
	Fields     []Field
	hidesFiles bool
}

type Reference struct {
	Target string
	Path   string
}

type scalar struct {
	kind Kind
	name string
}

type importedType struct {
	source string
	name   string
}
