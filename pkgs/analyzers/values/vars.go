package values

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "values",
	Doc:  "enforces that Deps, Handlers, Middlewares, Routers and resource structs hold values, not pointers",
	Run:  run,
}

var rootStructs = map[string]string{
	"handlers":    "Handlers",
	"middlewares": "Middlewares",
	"routers":     "Routers",
	"types":       "Deps",
}

var resourceSuffixes = map[string]string{
	"handlers":    "Handler",
	"middlewares": "Middleware",
	"routers":     "Router",
}
