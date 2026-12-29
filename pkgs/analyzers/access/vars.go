package access

import (
	"net/http"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Name:      "access",
	Doc:       "enforces that every route says who may use it",
	Run:       run,
	FactTypes: []analysis.Fact{&publicRoutes{}},
}

var (
	writes      = []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	registrars  = map[string]bool{"Router": true, "App": true, "Group": true, "Register": true, "Registering": true}
	routeWrites = map[string][]string{
		"Get": nil, "Head": nil, "Connect": nil, "Options": nil, "Trace": nil, "Query": nil,
		"Post": {http.MethodPost}, "Put": {http.MethodPut}, "Patch": {http.MethodPatch}, "Delete": {http.MethodDelete},
		"All": writes, "Add": writes,
	}
)
