package main

import "regexp"

var (
	pingerDependency = regexp.MustCompile(`(?m)^\s+Pinger\s+Pinger$`)
	supportEntries   = map[string]string{
		"routers/app.go":              "NewApp",
		"types/typestest/deps.go":     "NewDeps",
		"views/errorpages/html.templ": "ShowHTML",
		"views/errorpages/json.go":    "ShowJSON",
		"views/errorpages/xml.go":     "ShowXML",
	}
)
