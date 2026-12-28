package scaffold

import (
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
)

type Project struct {
	Name          string
	Module        string
	Formats       []models.Format
	Database      models.Database
	FibrilVersion string
	FibrilSource  string
}

type Resource struct {
	Module   string
	Resource models.Resource
	Actions  []Action
	Formats  []models.Format
}

type Action struct {
	models.Action
	Resource models.Resource
	Route    models.Route
}

type Model struct {
	schema.Model
	Module string
}

type Migration struct {
	Migration models.Migration
}

type Crud struct {
	Module     string
	Model      schema.Model
	Resource   models.Resource
	Formats    []models.Format
	References []Reference
	List       models.Action
	Show       models.Action
	New        models.Action
	Create     models.Action
	Edit       models.Action
	Update     models.Action
	Delete     models.Action
}

type Reference struct {
	Type     string
	Package  string
	Plural   string
	Label    string
	LabelKey string
	Paths    []string
}

type crudFields struct {
	crud       Crud
	fields     []schema.Field
	isNested   bool
	isOptional bool
}

type crudGroup struct {
	Name   string
	Fields crudFields
}

type crudField struct {
	Field      schema.Field
	crud       Crud
	document   string
	isNested   bool
	isOptional bool
}

type formatValues struct {
	Formats []models.Format
}

type projectValues struct {
	formatValues
	Name            string
	Module          string
	FibrilVersion   string
	FibrilSource    string
	GoVersion       string
	FiberVersion    string
	FiberCLIVersion string
	TemplVersion    string
	MongoVersion    string
	Mongo           bool
	DatabaseName    string
}

type resourceValues struct {
	formatValues
	Module  string
	Name    string
	Package string
	Type    string
	Actions []Action
}

type actionValues struct {
	resourceValues
	Action Action
}
