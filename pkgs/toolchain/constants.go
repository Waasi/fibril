package toolchain

const (
	FiberTool    = "github.com/gofiber/cli/fiber"
	FiberInstall = "go get -tool " + FiberTool + "@latest"
	TemplTool    = "github.com/a-h/templ/cmd/templ"

	dockerInstall = "install Docker from https://docs.docker.com/get-started/get-docker, or set MONGO_URI to a running MongoDB"
	goInstall     = "install Go from https://go.dev/dl"
	linterInstall = "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
	templInstall  = "go get -tool " + TemplTool
)
