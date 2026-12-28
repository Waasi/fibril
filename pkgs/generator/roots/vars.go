package roots

import "embed"

//go:embed templates
var templates embed.FS

var kinds = []kind{
	{folder: "handlers", suffix: "Handler"},
	{folder: "middlewares", suffix: "Middleware"},
	{folder: "routers", suffix: "Router"},
}

var preferredLabels = []string{"Name", "Title", "Label", "Email", "Code"}

var generatedLists = []string{"types/models.go", "pkgs/mongo/models.go", "types/typestest/models.go"}
