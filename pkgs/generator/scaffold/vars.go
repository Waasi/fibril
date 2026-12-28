package scaffold

import (
	"embed"
	"regexp"
)

//go:embed all:templates
var templates embed.FS

var unsafeInDatabaseName = regexp.MustCompile(`[^A-Za-z0-9_-]+`)
