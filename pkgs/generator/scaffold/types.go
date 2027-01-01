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
	Compose       bool
	FibrilVersion string
	FibrilSource  string
}

type Support struct {
	Name        string
	Module      string
	Formats     []models.Format
	Mongo       bool
	CrossOrigin bool
	Components  bool
	Pinger      bool
	Mailer      bool
	Storage     bool
}

type Email struct {
	models.Email
	Module string
	HTML   bool
}

type Auth struct {
	Module    string
	HTML      bool
	JSON      bool
	HTMLEmail bool

	OnlyArgon2id bool
}

type ClerkAuth struct {
	Module string
	HTML   bool
}

type EmailSupport struct {
	Name string
	HTML bool
}

type Resource struct {
	Module   string
	Resource models.Resource
	Actions  []Action
	Formats  []models.Format

	RequiresUser bool
}

type Action struct {
	models.Action
	Resource    models.Resource
	Route       models.Route
	Status      int
	Spelling    string
	Builder     string
	Access      string
	IsSignedIn  bool
	NeedsTest   bool
	IsUnchecked bool
}

type Model struct {
	schema.Model
	Module string
}

type Migration struct {
	Migration models.Migration
}

type AuthSwitch struct {
	Migration  models.Migration
	Collection string
	ToClerk    bool
}

type Crud struct {
	accessValues
	IsPartial  bool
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
	Upload     models.Action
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

type change struct {
	Field     string
	Statement string
}

type changedField struct {
	Name  string
	Label string
}

type sampleFile struct {
	ending    string
	mediaType string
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
	Compose         bool
	DatabaseName    string
}

type resourceValues struct {
	formatValues
	accessValues
	Module  string
	Name    string
	Package string
	Type    string
	Path    string
	Actions []Action
}

type accessValues struct {
	RequiresUser bool
}

type actionValues struct {
	resourceValues
	Action Action
}

type StorageSupport struct{}

type FileComponents struct{}
