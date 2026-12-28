package pureviews

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "pureviews",
	Doc:  "enforces that views take data and return output, without Fiber, implementations or Deps",
	Run:  run,
}
