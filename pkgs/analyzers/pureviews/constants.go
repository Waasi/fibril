package pureviews

const (
	fiberPath = "github.com/gofiber/fiber"

	fiberMessage          = "Views must not import Fiber. Take the data as an argument and let the handler render the result."
	implementationMessage = "Views must not import implementations from pkgs/. Load the data in the handler and pass it in."
	depsMessage           = "Views must not use types.Deps. Load the data in the handler and pass it in."
)
