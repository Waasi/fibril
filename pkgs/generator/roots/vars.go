package roots

import "embed"

//go:embed templates
var templates embed.FS

var kinds = []kind{
	{folder: "handlers", suffix: "Handler"},
	{folder: "middlewares", suffix: "Middleware"},
	{folder: "routers", suffix: "Router"},
}
