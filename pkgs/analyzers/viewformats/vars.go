package viewformats

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "viewformats",
	Doc:  "enforces that every format an action renders comes from a view function of its resource",
	Run:  run,
}

var viewFiles = map[string]string{
	"HTML": "html.templ",
	"JSON": "json.go",
	"XML":  "xml.go",
}
