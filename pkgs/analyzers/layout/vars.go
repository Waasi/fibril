package layout

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "layout",
	Doc:  "enforces where packages live and which of them may import each other",
	Run:  run,
}

var edgeFolders = map[string]bool{
	"handlers":    true,
	"middlewares": true,
	"routers":     true,
	"views":       true,
}
