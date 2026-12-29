package conventions

import (
	"html/template"
	"regexp"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3/extractors"
)

var (
	errorTemplate = template.Must(template.New("error").Parse(
		`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>{{.Status}} {{.Message}}</title></head>` +
			`<body><h1>{{.Status}}</h1><p>{{.Message}}</p></body></html>`))
	bearerToken = extractors.FromAuthHeader(bearerScheme)
	longAgo     = time.Unix(1, 0)
	closureName = regexp.MustCompile(`^(func)?\d+$`)

	trackerCreation sync.Mutex
)
