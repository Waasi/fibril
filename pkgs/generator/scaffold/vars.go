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
	registeredWrite      = regexp.MustCompile(`\bapp\.(Post|Put|Patch|Delete)\("([^"]+)"`)
	mediaTypes           = map[models.Format]string{
		models.HTML: "fiber.MIMETextHTML",
		models.JSON: "fiber.MIMEApplicationJSON",
		models.XML:  "fiber.MIMEApplicationXML, fiber.MIMETextXML",
	}
	tokenFiles = map[string]bool{
		"handlers/authentication/tokens.go":         true,
		"handlers/authentication/tokens_test.go":    true,
		"handlers/authentication/refresh.go":        true,
		"handlers/authentication/refresh_test.go":   true,
		"handlers/authentication/show_keys.go":      true,
		"handlers/authentication/show_keys_test.go": true,
		"views/authentication/json.go":              true,
	}
	systemDatabases = map[string]bool{"admin": true, "config": true, "local": true}
)
