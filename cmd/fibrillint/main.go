package main

import (
	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/waasi/fibril/pkgs/analyzers/fiberimports"
	"github.com/waasi/fibril/pkgs/analyzers/handlershape"
	"github.com/waasi/fibril/pkgs/analyzers/pureviews"
	"github.com/waasi/fibril/pkgs/analyzers/routed"
	"github.com/waasi/fibril/pkgs/analyzers/routershape"
	"github.com/waasi/fibril/pkgs/analyzers/values"
	"github.com/waasi/fibril/pkgs/analyzers/viewformats"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/contracts"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/deps"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/fileroles"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/layout"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/nocomment"
	"github.com/waasi/waasi-stack/golint-rules/pkgs/nosleep"
)

func main() {
	layout.SetEdges("handlers", "middlewares", "routers", "views")

	multichecker.Main(
		contracts.Analyzer,
		deps.Analyzer,
		fiberimports.Analyzer,
		fileroles.Analyzer,
		handlershape.Analyzer,
		layout.Analyzer,
		nocomment.Analyzer,
		nosleep.Analyzer,
		pureviews.Analyzer,
		routed.Analyzer,
		routershape.Analyzer,
		values.Analyzer,
		viewformats.Analyzer,
	)
}
