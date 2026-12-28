package conventions

import (
	"html/template"
	"regexp"
)

var (
	errorTemplate = template.Must(template.New("error").Parse(
		`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>{{.Status}} {{.Message}}</title></head>` +
			`<body><h1>{{.Status}}</h1><p>{{.Message}}</p></body></html>`))
	closureName = regexp.MustCompile(`^(func)?\d+$`)
)
