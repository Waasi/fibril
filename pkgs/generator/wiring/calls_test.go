package wiring_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/wiring"
)

const (
	freshApp = `package routers

import (
	"demo/middlewares"

	"github.com/waasi/fibril/pkgs/conventions"
)

func NewApp(deps types.Deps) *fiber.App {
	app := fiber.New()
	shared := middlewares.New(deps)
	app.Use(shared.Logging.LogRequest)
	app.Use(conventions.Recover(), shared.CrossOrigin.Protect)
	return app
}
`
	freshMigrate = `package main

func run() error {
	return runner.AfterUp(stores.CreateIndexes).Execute(ctx, arguments)
}
`
	freshTestDeps = `package typestest

func NewDeps() types.Deps {
	return types.Deps{
		Models: NewModels(),
	}
}
`
)

type change func(content []byte) ([]byte, error)

func use(content []byte) ([]byte, error) { return wiring.Use(content, "Authentication.Authenticate") }

func chain(content []byte) ([]byte, error) {
	return wiring.Chain(content, "AfterUp", "createAuthenticationIndexes")
}

func wrap(content []byte) ([]byte, error) { return wiring.Wrap(content, "withAuthentication") }

func TestCallsAreChangedOnce(t *testing.T) {
	for name, test := range map[string]struct {
		source, want string
		apply        change
	}{
		"middleware": {freshApp, "app.Use(conventions.Recover(), shared.CrossOrigin.Protect, shared.Authentication.Authenticate)", use},
		"middleware you moved": {
			strings.Replace(freshApp, "	return app", "	app.Use(shared.Authentication.Authenticate)\n	return app", 1),
			"Authentication.Authenticate", use,
		},
		"middleware under another name": {
			strings.NewReplacer("shared", "own", `"demo/middlewares"`, `web "demo/middlewares"`, "middlewares.New", "web.New").Replace(freshApp),
			"own.CrossOrigin.Protect, own.Authentication.Authenticate)", use,
		},
		"middlewares on their own lines": {
			strings.Replace(freshApp, "conventions.Recover(), shared.CrossOrigin.Protect", "\n\t\tconventions.Recover(),\n\t\tshared.CrossOrigin.Protect,\n\t", 1),
			"shared.CrossOrigin.Protect, shared.Authentication.Authenticate,\n", use,
		},
		"next middleware": {freshApp, "shared.CrossOrigin.Protect)\n\tapp.Use(conventions.ServeFiles(storage.NewLinks(deps.Storage)))\n\treturn app", wiring.ServeFiles},
		"files with other names": {
			strings.NewReplacer("deps", "own", "conventions.", "web.", `"github.com/waasi/fibril/pkgs/conventions"`, `web "github.com/waasi/fibril/pkgs/conventions"`).Replace(freshApp),
			"\tapp.Use(web.ServeFiles(storage.NewLinks(own.Storage)))\n", wiring.ServeFiles,
		},
		"step":             {freshMigrate, "runner.AfterUp(stores.CreateIndexes).AfterUp(createAuthenticationIndexes).Execute(", chain},
		"step after a run": {strings.Replace(freshMigrate, "AfterUp(stores.CreateIndexes)", "AfterUp(first).AfterUp(second)", 1), "AfterUp(second).AfterUp(createAuthenticationIndexes).Execute(", chain},
		"dependencies":     {freshTestDeps, "return withAuthentication(types.Deps{\n\t\tModels: NewModels(),\n\t})", wrap},
	} {
		changed, err := test.apply([]byte(test.source))
		check(t, name, string(changed), err, test.want)
		again, err := test.apply(changed)
		if err != nil || string(again) != string(changed) {
			t.Errorf("%s: a second time: %v\n%s", name, err, again)
		}
	}
}

func TestCallsOfAnotherShapeAreRefused(t *testing.T) {
	for name, test := range map[string]struct {
		source string
		apply  change
	}{
		"no middlewares":            {strings.Replace(freshApp, "shared := middlewares.New(deps)", "", 1), use},
		"another package's New":     {strings.Replace(freshApp, "middlewares.New", "others.New", 1), use},
		"nothing recovers":          {strings.Replace(freshApp, "conventions.Recover(), ", "", 1), use},
		"files without Deps":        {strings.Replace(freshApp, "deps types.Deps", "", 1), wiring.ServeFiles},
		"files with unused Deps":    {strings.Replace(freshApp, "deps types.Deps", "_ types.Deps", 1), wiring.ServeFiles},
		"files of another recover":  {strings.Replace(freshApp, "waasi/fibril/pkgs/conventions", "demo/conventions", 1), wiring.ServeFiles},
		"files and no recover":      {strings.Replace(freshApp, "conventions.Recover(), ", "", 1), wiring.ServeFiles},
		"no step":                   {"package main\n\nfunc run() error { return runner.Execute() }\n", chain},
		"dependencies built by you": {"package typestest\n\nfunc NewDeps() types.Deps { return build() }\n", wrap},
	} {
		if got, err := test.apply([]byte(test.source)); !errors.Is(err, wiring.ErrUnexpectedShape) || got != nil {
			t.Errorf("%s: got %v\n%s", name, err, got)
		}
	}
}

func TestBrokenFilesAreRefused(t *testing.T) {
	fields := func(content []byte) ([]byte, error) {
		_, err := wiring.Fields(content, "User")
		return nil, err
	}
	for name, apply := range map[string]change{"use": use, "chain": chain, "wrap": wrap, "files": wiring.ServeFiles, "fields": fields} {
		if _, err := apply([]byte("package main\n\nfunc {")); err == nil || errors.Is(err, wiring.ErrUnexpectedShape) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestADependencyCanHaveATypeOfTheProject(t *testing.T) {
	own := wiring.Dependency{Name: "Auth", Type: "Authentication"}
	declared, err := wiring.Declare([]byte(freshTypes), own)
	check(t, "own type", string(declared), err, "Auth Authentication\n")
	if again, err := wiring.Declare(declared, own); err != nil || string(again) != string(declared) {
		t.Errorf("a second time: %v\n%s", err, again)
	}
	for _, other := range []string{"Session", "auth.Authentication", "*Authentication"} {
		source := strings.Replace(string(declared), "Auth Authentication", "Auth "+other, 1)
		if _, err := wiring.Declare([]byte(source), own); !errors.Is(err, wiring.ErrConflict) {
			t.Errorf("%s: got %v", other, err)
		}
	}
}

func TestTheFieldsOfAStructAreListed(t *testing.T) {
	source := "package users\n\ntype ID string\n\ntype User struct {\n\tdata.Document `bson:\",inline\"`\n\tFirst, Last string\n\tEmail string `bson:\"email\" validate:\"required\"`\n}\n"
	fields, err := wiring.Fields([]byte(source), "User")
	if err != nil || len(fields) != 3 {
		t.Fatalf("got %+v, %v", fields, err)
	}
	if email := fields[2]; fields[1].Name != "Last" || email.Name != "Email" || email.Type != "string" || email.Tag.Get("bson") != "email" {
		t.Errorf("got %+v", fields)
	}
	for _, name := range []string{"Account", "ID"} {
		if _, err := wiring.Fields([]byte(source), name); !errors.Is(err, wiring.ErrUnexpectedShape) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
