package main

import (
	"regexp"

	"github.com/waasi/fibril/pkgs/generator/wiring"
)

var (
	pingerDependency = regexp.MustCompile(`(?m)^\s+Pinger\s+Pinger$`)
	mailerDependency = wiring.Dependency{Name: "Mailer", Type: "Mailer", Import: "github.com/waasi/fibril/pkgs/mail"}
	sesSettings      = []string{"MAIL_FROM=shop@example.com", "AWS_REGION=us-east-1"}
	supportEntries   = map[string]string{
		"routers/app.go":              "NewApp",
		"types/typestest/deps.go":     "NewDeps",
		"views/errorpages/html.templ": "ShowHTML",
		"views/errorpages/json.go":    "ShowJSON",
		"views/errorpages/xml.go":     "ShowXML",
	}
)
