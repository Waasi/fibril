package toolchain

const (
	FiberTool    = "github.com/gofiber/cli/fiber"
	FiberInstall = "go get -tool " + FiberTool + "@latest"
	TemplTool    = "github.com/a-h/templ/cmd/templ"

	setAddress    = "set MONGO_URI in .env to a MongoDB that is running: on this machine, in a container or hosted, such as Atlas"
	startCompose  = "start it with docker compose up -d --wait, or set MONGO_URI in .env to another MongoDB"
	goInstall     = "install Go from https://go.dev/dl"
	linterInstall = "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
	templInstall  = "go get -tool " + TemplTool
)
