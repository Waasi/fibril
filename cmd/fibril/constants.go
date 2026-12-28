package main

const (
	templDirective  = "//go:generate go tool templ generate -path ../.."
	errorFormatList = "return []conventions.Format{\n"
	skipTestsHelp   = "don't create tests"
)
