package tested

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "tested",
	Doc:  "enforces that every action of a handler package has a test",
	Run:  run,
}
