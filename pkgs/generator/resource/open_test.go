package resource_test

import (
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/resource"
)

func TestOpenWrites(t *testing.T) {
	listed := []string{"POST /hooks", "PUT /open/:id", "POST /a/"}
	for body, want := range map[string]bool{
		`app.Get("/a", everyone, show)`:                                                                       false,
		`app.Post("/a", everyone, show)`:                                                                      true,
		`app.Post("/a", show)`:                                                                                true,
		`app.Post("/a", signedIn, show)`:                                                                      false,
		`app.Post("/a", conventions.RequireUser("/sign-in"), show)`:                                           false,
		`app.Post("/a", show, signedIn)`:                                                                      true,
		`app.Post("/a", func(ctx fiber.Ctx) error { return nil }, signedIn, show)`:                            true,
		`app.Post("/a", signedIn, show); app.Delete("/a/:id", everyone, show)`:                                true,
		`app.Post("/hooks", everyone, show)`:                                                                  false,
		`app.Put("/hooks", everyone, show)`:                                                                   true,
		`app.Post("/a/", everyone, show)`:                                                                     false,
		`const path = "/hooks"; app.Post(path, everyone, show)`:                                               false,
		`app.Post(path(), everyone, show)`:                                                                    true,
		`app.All("/a", everyone, show)`:                                                                       true,
		`app.All("/a", signedIn, show)`:                                                                       false,
		`app.Add([]string{"GET"}, "/a", everyone, show)`:                                                      false,
		`app.Add([]string{"GET", "patch"}, "/a", everyone, show)`:                                             true,
		`app.Add([]string{"POST"}, "/hooks", everyone, show)`:                                                 false,
		`app.Add(methods, "/a", everyone, show)`:                                                              true,
		`app.Use("/a", signedIn); app.Post("/a/:id", show)`:                                                   false,
		`app.Use("/a/*", signedIn); app.Post("/a", show)`:                                                     false,
		`app.Use(signedIn); app.Post("/a", show)`:                                                             false,
		`app.Use(signedIn, "/a"); app.Post("/b", show)`:                                                       true,
		`app.Use(prefix, signedIn); app.Post("/b", show)`:                                                     true,
		`app.Use([]string{"/a", "/b"}, signedIn); app.Post("/b", show)`:                                       false,
		`app.Post("/a", show); app.Use("/a", signedIn)`:                                                       true,
		`if app != nil { app.Use("/a", signedIn) }; app.Post("/a", show)`:                                     true,
		`if app != nil { app.Use("/a", signedIn); app.Post("/a", show) }`:                                     false,
		`api := app.Group("/api", everyone); api.Post("/a", show)`:                                            true,
		`api := app.Group("/api", signedIn); api.Post("/a", show)`:                                            false,
		`api := app.Group("/api"); api.Use(signedIn); api.Post("/a", show)`:                                   false,
		`app.Use("/api", signedIn); api := app.Group("/api"); api.Post("/a", show)`:                           false,
		`api := app.Group("/api", signedIn); api = app.Group("/b"); api.Post("/", show)`:                      true,
		`open := app.Group("/open"); open.Put("/:id", everyone, show)`:                                        false,
		`app.Group("/open").Put("/:id", everyone, show)`:                                                      false,
		`app.Route("/open", func(app fiber.Router) { app.Put("/:id", everyone, show) })`:                      false,
		`app.Use("/a", signedIn); app.Route("/b", func(app fiber.Router) { app.Post("/a", show) })`:           true,
		`app.Route("/b", func(b fiber.Router) { b.Use(signedIn); b.Post("/a", show) })`:                       false,
		`app.RouteChain("/hooks").Get(everyone, show).Post(everyone, show)`:                                   false,
		`app.RouteChain("/a").Get(everyone, show).Post(everyone, show)`:                                       true,
		`app.RouteChain("/a").Post(signedIn, show)`:                                                           false,
		`app.Get("/a", everyone, show).Post("/b", everyone, show)`:                                            true,
		`app.Use("/a", signedIn); app.Domain("x.example").Post("/a", show)`:                                   true,
		`app.Use(signedIn); other := fiber.New(); other.Post("/a", show)`:                                     true,
		`_ = app.Group("/a", signedIn); missing.Post("/a", show)`:                                             true,
		`router.app.Post("/a", show)`:                                                                         true,
		`cache := router.cache; cache.Get("/a", show)`:                                                        false,
		`var api fiber.Router = app; if app != nil { api = app.Group("/b", signedIn) }; api.Post("/a", show)`: true,
		`var api fiber.Router; api = app.Group("/b", signedIn); api.Post("/a", show)`:                         false,
		`api := app; if app != nil { api = app.Group("/b", signedIn) }; api.Post("/a", show)`:                 true,
		`var api = app.Group("/open"); api.Put("/:id", everyone, show)`:                                       false,
		`var api = app.Group("/b", signedIn); api.Put("/:id", show)`:                                          false,
		`var api, _ = groups(app); api.Post("/a", show)`:                                                      true,
	} {
		body = strings.NewReplacer("signedIn", "router.middlewares.Authentication.RequireUser", "show", "router.handlers.User.GetUser", "everyone", "conventions.Public").Replace(body)
		source := "package user\n\nimport (\n\t\"github.com/gofiber/fiber/v3\"\n\n\t\"github.com/waasi/fibril/pkgs/conventions\"\n)\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\t" + body + "\n}\n"
		if got, err := resource.HasOpenWrites([]byte(source), listed); err != nil || got != want {
			t.Errorf("%s: %v, %v", body, got, err)
		}
	}
	if _, err := resource.HasOpenWrites([]byte("package"), nil); err == nil {
		t.Error("a file that can't be read is taken as protected")
	}
}
