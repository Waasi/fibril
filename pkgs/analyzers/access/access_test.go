package access_test

import (
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/analyzers/access"
	"github.com/waasi/fibril/pkgs/analyzers/lintertest"
)

const undeclared = " // want `doesn't say who may use it.*RequireUser.*conventions.Public`"

const listed = `{"formats": ["html"], "publicWrites": ["POST /sign-in", "PUT /open/:id"]}`

const alone = "package routers // want `No public route uses \"POST /sign-in\"` `No public route uses \"PUT /open/:id\"`\n"

func roots(problems string) string {
	return "package routers" + problems + "\n\nimport (\n\t\"demo/handlers\"\n\t\"demo/middlewares\"\n\t\"demo/routers/user\"\n)\n\ntype Routers struct{ User user.UserRouter }\n\nfunc New(handlers handlers.Handlers, middlewares middlewares.Middlewares) Routers {\n\treturn Routers{User: user.New(handlers, middlewares)}\n}\n"
}

func write(entry string) string {
	return " // want `Anyone can change data with " + entry + "\\. .*publicWrites in fibril.json`"
}

func routes(writes, body string) string {
	name := "package user"
	if writes != "" {
		name += " // want package:`\\) " + writes + "}$`"
	}
	body = strings.NewReplacer("signedIn", "router.middlewares.Authentication.RequireUser", "show", "router.handlers.User.GetUser", "everyone", "conventions.Public").Replace(body)
	return name + "\n\nimport (\n\t\"github.com/gofiber/fiber/v3\"\n\t\"github.com/waasi/fibril/pkgs/conventions\"\n\n\t\"demo/handlers\"\n\t\"demo/middlewares\"\n)\n\nvar _ = conventions.Public\n\ntype UserRouter struct {\n\thandlers handlers.Handlers\n\tmiddlewares middlewares.Middlewares\n}\n\nfunc New(handlers handlers.Handlers, middlewares middlewares.Middlewares) UserRouter {\n\treturn UserRouter{handlers: handlers, middlewares: middlewares}\n}\n\nfunc (router UserRouter) Register(app fiber.Router) {\n" + body + "\n}\n"
}

func TestAccess(t *testing.T) {
	for _, test := range []struct{ name, writes, body string }{
		{"signed-in route", "", `app.Post("/a", signedIn, show)`},
		{"called directly", "", `app.Post("/a", conventions.RequireUser("/sign-in"), show)`},
		{"middlewares in a variable", "", `shared := router.middlewares.Authentication; app.Post("/a", shared.RequireUser, show)`},
		{"public route", "", `app.Get("/a", everyone, show)`},
		{"undeclared route", "", `app.Get("/a", show)` + undeclared},
		{"undeclared write", "", `app.Post("/sign-in", show)` + undeclared},
		{"declared after the handler", "", `app.Get("/a", show, signedIn)` + undeclared},
		{"declared after a function", "", `app.Get("/a", func(ctx fiber.Ctx) error { return nil }, signedIn)` + undeclared},
		{"other middleware", "", `app.Get("/a", router.middlewares.Logging.LogRequest, show)` + undeclared},
		{"listed write", "POST /sign-in", `app.Post("/sign-in", everyone, show)`},
		{"listed under a group", "PUT /open/:id", `app.Group("/open", everyone).Put("/:id", show)`},
		{"unlisted write", "POST /a", `app.Post("/a", everyone, show)` + write("POST /a")},
		{"listed with another method", "DELETE /sign-in", `app.Delete("/sign-in", everyone, show)` + write("DELETE /sign-in")},
		{"every method", "POST /sign-in PUT /sign-in PATCH /sign-in DELETE /sign-in", "app.All(\"/sign-in\", everyone, show) // want `PUT /sign-in` `PATCH /sign-in` `DELETE /sign-in`"},
		{"added methods", "PATCH /a", `app.Add([]string{"GET", "PATCH"}, "/a", everyone, show)` + write("PATCH /a")},
		{"added reads", "", `app.Add([]string{"GET"}, "/a", everyone, show)`},
		{"unknown path", "", "path := string(app.(interface{ Path() []byte }).Path()); app.Post(path, everyone, show) // want `its path must be listed in publicWrites`"},
		{"constant path", "POST /sign-in", `const path = "/sign-in"; app.Post(path, everyone, show)`},
		{"use before", "", `app.Use("/a", signedIn); app.Post("/a/:id", show)`},
		{"use without a path", "", `app.Use(signedIn); app.Post("/a", show)`},
		{"use with several paths", "", `app.Use([]string{"/a", "/b"}, signedIn); app.Post("/b", show)`},
		{"use after", "", `app.Get("/a", show)` + undeclared + "\napp.Use(\"/a\", signedIn)"},
		{"use of another path", "", `app.Use("/a", signedIn); app.Get("/ab", show)` + undeclared},
		{"use of a longer path", "", `app.Use("/a/b", signedIn); app.Get("/a", show)` + undeclared},
		{"use of a parameter", "", `app.Use("/a/:id", signedIn); app.Get("/a/new", show)`},
		{"use of one value", "", `app.Use("/a/new", signedIn); app.Get("/a/:id", show)` + undeclared},
		{"use of a wildcard", "", `app.Use("/a/*", signedIn); app.Get("/a", show); app.Post("/a/:id", show)`},
		{"use of every path", "", `app.Use("/*", signedIn); app.Get("/a", show)`},
		{"use of another wildcard", "", `app.Use("/a/*", signedIn); app.Get("/ab", show)` + undeclared},
		{"use of a wildcard inside", "", `app.Use("/a/*/b", signedIn); app.Get("/a/:id/b", show)` + undeclared},
		{"use with the path last", "", `app.Use(signedIn, "/a"); app.Post("/a", show); app.Get("/b", show)` + undeclared},
		{"use with several paths last", "", `app.Use(signedIn, []string{"/a"}); app.Post("/a", show); app.Get("/b", show)` + undeclared},
		{"use with a value of any type", "", `var first any = "/a"; app.Use(signedIn, first); app.Get("/b", show)` + undeclared},
		{"use with a list of any type", "", `app.Use([]any{"/a", signedIn}...); app.Get("/b", show)` + undeclared},
		{"use of an optional part", "", `app.Use("/a/:id", signedIn); app.Get("/a/:id?", show)` + undeclared},
		{"use with another case", "", `app.Use("/A", signedIn); app.Get("/a", show)` + undeclared},
		{"use in a condition", "", `if app != nil { app.Use("/a", signedIn); app.Get("/a", show) }; app.Get("/a", show)` + undeclared},
		{"use in a case", "", `switch { case app != nil: app.Use("/a", signedIn) }; app.Get("/a", show)` + undeclared},
		{"deferred use", "", `defer app.Use("/a", signedIn); app.Get("/a", show)` + undeclared},
		{"use of a group", "", `a := app.Group("/a"); a.Use(signedIn); a.Get("/b", show)`},
		{"signed-in group", "", `a := app.Group("/a", signedIn); a.Post("/b", show)`},
		{"undeclared group", "", `a := app.Group("/a"); a.Get("/b", show)` + undeclared},
		{"nested groups", "", `a := app.Group("/a", signedIn); b := a.Group("/b"); b.Post("/c", show)`},
		{"a group assigned twice", "", `a := app.Group("/a", signedIn); a = app.Group("/b"); a.Get("/c", show)` + undeclared},
		{"a group passed on", "", `register := func(a fiber.Router) { a.Get("/b", show)` + undeclared + "\n}; register(app.Group(\"/a\", signedIn))"},
		{"route function", "", `app.Route("/a", func(a fiber.Router) { a.Use(signedIn); a.Post("/b", show) })`},
		{"undeclared route function", "", `app.Route("/a", func(a fiber.Router) { a.Get("/b", show)` + undeclared + "\n})"},
		{"route chain", "", `app.RouteChain("/a").Get(everyone, show).Post(show)` + undeclared},
		{"covered route chain", "", `app.Use("/a", signedIn); app.RouteChain("/a").Get(show).Post(show)`},
		{"chained routes", "", `app.Get("/a", everyone, show).Get("/b", show)` + undeclared},
		{"another host", "", `app.Use(signedIn); app.Domain("x.example").Get("/a", show)` + undeclared},
		{"another app", "", `app.Use(signedIn); other := fiber.New(); other.Get("/a", show)` + undeclared},
		{"public and signed-in", "", "app.Get(\"/a\", everyone, signedIn, show) // want `conventions.Public has no effect here`"},
		{"public under signed-in", "", "app.Use(\"/a\", signedIn); app.Get(\"/a\", everyone, show) // want `conventions.Public has no effect here`"},
		{"public use under signed-in", "", "app.Use(\"/a\", signedIn); app.Use(\"/a/b\", everyone) // want `conventions.Public has no effect here`\napp.Get(\"/a/b\", show)"},
		{"public use of the same path", "", "app.Use(\"/a\", signedIn); app.Use([]string{\"/b\", \"/a\"}, everyone) // want `conventions.Public has no effect here`"},
		{"public use of another path", "", `app.Use("/a", signedIn); app.Use("/b", everyone); app.Get("/b", show)`},
		{"write with a trailing slash", "POST /a/", `app.Post("/a/", everyone, show)` + write("POST /a/")},
		{"write to a group", "POST /", `app.Post("/", everyone, show)` + write("POST /")},
		{"signed-in under public", "", `app.Use("/a", everyone); app.Get("/a", show); app.Post("/a", signedIn, show)`},
		{"unlisted under public", "POST /a", `app.Use("/a", everyone); app.Post("/a", show)` + write("POST /a")},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			lintertest.Run(t, access.Analyzer, map[string]string{"routers/user/user.go": routes(test.writes, "\t"+test.body), "fibril.json": listed, "routers/roots.go": alone})
		})
	}
}

func TestPublicWritesOutsideTheRouters(t *testing.T) {
	lintertest.Run(t, access.Analyzer, map[string]string{
		"fibril.json":        listed,
		"routers/roots.go":   alone,
		"cmd/server/main.go": "package main\n\nimport (\n\t\"github.com/gofiber/fiber/v3\"\n\t\"github.com/waasi/fibril/pkgs/conventions\"\n)\n\nfunc main() {\n\tapp := fiber.New()\n\tapp.Post(\"/sign-in\", conventions.Public, nil) // want `Anyone can change data with POST /sign-in\\. .*move the route to routers/`\n}\n",
	})
}

func TestPublicWritesWithoutSignIn(t *testing.T) {
	lintertest.Run(t, access.Analyzer, map[string]string{
		"cmd/server/main.go":   "package main\n\nimport (\n\t\"github.com/gofiber/fiber/v3\"\n\t\"github.com/waasi/fibril/pkgs/conventions\"\n)\n\nfunc main() {\n\tapp := fiber.New()\n\tapp.Post(\"/sign-in\", conventions.Public, nil)\n}\n",
		"middlewares/roots.go": "package middlewares\n\nimport \"demo/middlewares/logging\"\n\ntype Middlewares struct {\n\tAuthentication struct{ RequireUser any }\n\tLogging logging.LoggingMiddleware\n}\n",
		"fibril.json":          `{}`,
		"routers/user/user.go": routes("POST /a", "\tapp.Post(\"/a\", everyone, show); app.Get(\"/b\", show)"+undeclared),
	})
}

func TestEntriesThatNoPublicWriteUses(t *testing.T) {
	for name, test := range map[string]struct{ config, problems, body string }{
		"used":       {`{"publicWrites": ["POST /a"]}`, "", `app.Post("/a", everyone, show)`},
		"removed":    {`{"publicWrites": ["POST /a", "POST /b"]}`, " // want `No public route uses \"POST /b\"`", `app.Post("/a", everyone, show)`},
		"misspelled": {`{"publicWrites": ["POST /a", "post /a/"]}`, " // want `No public route uses \"post /a/\"`", `app.Post("/a", everyone, show)`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lintertest.Run(t, access.Analyzer, map[string]string{"fibril.json": test.config, "routers/roots.go": roots(test.problems), "routers/user/user.go": routes("POST /a", "\t"+test.body)})
		})
	}
	lintertest.Run(t, access.Analyzer, map[string]string{"fibril.json": `{"publicWrites": ["GET /a"]}`, "routers/roots.go": roots(" // want `No public route uses \"GET /a\"`"), "routers/user/user.go": routes("", "\tapp.Get(\"/a\", everyone, show)")})
}
