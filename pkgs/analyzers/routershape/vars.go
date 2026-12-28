package routershape

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "routershape",
	Doc:  "enforces that router packages define a router struct built from Handlers and Middlewares",
	Run:  run,
}
