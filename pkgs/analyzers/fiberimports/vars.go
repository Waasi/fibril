package fiberimports

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "fiberimports",
	Doc:  "enforces that only handlers, middlewares, routers and cmd import Fiber",
	Run:  run,
}

var allowedFolders = map[string]bool{
	"cmd":         true,
	"handlers":    true,
	"middlewares": true,
	"routers":     true,
	"views":       true,
}
