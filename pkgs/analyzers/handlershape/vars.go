package handlershape

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "handlershape",
	Doc:  "enforces that handler and middleware packages define a struct of fiber.Handler fields and a New that sets them all",
	Run:  run,
}

var suffixes = map[string]string{
	"handlers":    "Handler",
	"middlewares": "Middleware",
}
