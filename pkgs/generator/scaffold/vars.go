package scaffold

import (
	"embed"
	"regexp"

	"github.com/waasi/fibril/pkgs/models"
)

//go:embed all:templates
var templates embed.FS

var (
	unsafeInDatabaseName = regexp.MustCompile(`[^A-Za-z0-9_-]+`)
	mediaTypes           = map[models.Format]string{
		models.HTML: "fiber.MIMETextHTML",
		models.JSON: "fiber.MIMEApplicationJSON",
		models.XML:  "fiber.MIMEApplicationXML, fiber.MIMETextXML",
	}
	systemDatabases = map[string]bool{"admin": true, "config": true, "local": true}
)
