package resource

import "github.com/waasi/fibril/pkgs/models"

type Request struct {
	Root       string
	Module     string
	Resource   models.Resource
	Actions    []models.Action
	Route      *models.Route
	Formats    []models.Format
	SkipRoutes bool
}

type Plan struct {
	Files      []models.File
	RouteLines []string
	RoutesFile string
}

type Removal struct {
	Folders []string
	Files   []string
	Edited  []string
}
