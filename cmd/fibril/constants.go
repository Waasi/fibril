package main

const (
	templDirective   = "//go:generate go tool templ generate -path ../.."
	errorPagesFolder = "views/errorpages"
	errorTypesPath   = errorPagesFolder + "/types.go"
	errorFormatList  = "return []conventions.Format{\n"
	skipTestsHelp    = "don't create tests"
)
