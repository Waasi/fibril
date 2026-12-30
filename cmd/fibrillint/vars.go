package main

import (
	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/access"
	"github.com/waasi/fibril/pkgs/analyzers/fiberimports"
	"github.com/waasi/fibril/pkgs/analyzers/handlershape"
	"github.com/waasi/fibril/pkgs/analyzers/layout"
	"github.com/waasi/fibril/pkgs/analyzers/puremodels"
	"github.com/waasi/fibril/pkgs/analyzers/pureviews"
	"github.com/waasi/fibril/pkgs/analyzers/routed"
	"github.com/waasi/fibril/pkgs/analyzers/routershape"
	"github.com/waasi/fibril/pkgs/analyzers/storageimports"
	"github.com/waasi/fibril/pkgs/analyzers/tested"
	"github.com/waasi/fibril/pkgs/analyzers/values"
	"github.com/waasi/fibril/pkgs/analyzers/viewformats"
)

var rules = []*analysis.Analyzer{
	access.Analyzer,
	fiberimports.Analyzer,
	handlershape.Analyzer,
	layout.Analyzer,
	puremodels.Analyzer,
	pureviews.Analyzer,
	routed.Analyzer,
	routershape.Analyzer,
	storageimports.Analyzer,
	tested.Analyzer,
	values.Analyzer,
	viewformats.Analyzer,
}
