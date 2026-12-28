package scaffold

import "github.com/waasi/fibril/pkgs/models"

type Project struct {
	Name          string
	Module        string
	Formats       []models.Format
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
