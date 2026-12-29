package resource

import "regexp"

var (
	writeMethods     = []string{"POST", "PUT", "PATCH", "DELETE"}
	resourceFolders  = []string{"handlers", "views", "routers"}
	templDeclaration = regexp.MustCompile(`(?m)^(?:templ|func|type|var|const|css|script)\s+(\w+)`)
	templImport      = regexp.MustCompile(`(?m)^\t"([^"]+)"\n`)
)
