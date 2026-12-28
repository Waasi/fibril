package toolchain

const (
	FiberTool    = "github.com/gofiber/cli/fiber"
	FiberInstall = "go get -tool " + FiberTool + "@latest"

	goInstall     = "install Go from https://go.dev/dl"
	linterInstall = "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
	templTool     = "github.com/a-h/templ/cmd/templ"
	templInstall  = "go get -tool " + templTool
	hooksInstall  = "make setup"
	hooksPath     = ".githooks"
)
