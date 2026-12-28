package routed

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name:      "routed",
	Doc:       "enforces that every handler field is used by a router",
	Run:       run,
	FactTypes: []analysis.Fact{&routedFields{}},
}
