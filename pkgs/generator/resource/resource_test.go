package resource

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/models"
)

func newRequest(t *testing.T, root string, formats []models.Format, names ...string) Request {
	t.Helper()
	user, err := models.ParseResource("user")
	if err != nil {
		t.Fatal(err)
	}
	request := Request{Root: root, Module: "demo", Resource: user, Formats: formats}
	for _, name := range names {
		action, err := models.ParseAction(user, name)
		if err != nil {
			t.Fatal(err)
		}
		request.Actions = append(request.Actions, action)
	}
	return request
}

func apply(t *testing.T, request Request) (Plan, models.Report) {
	t.Helper()
	plan, err := request.Plan()
	if err != nil {
		t.Fatal(err)
	}
	report, err := engine.Write(request.Root, plan.Files, engine.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return plan, report
}

func requireText(t *testing.T, root, path string, wanted ...string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range wanted {
		if !strings.Contains(string(content), text) {
			t.Errorf("%s misses %q:\n%s", path, text, content)
		}
	}
}

func TestNewResource(t *testing.T) {
	root := t.TempDir()
	plan, report := apply(t, newRequest(t, root, []models.Format{models.HTML, models.XML}, "list_users", "get_user"))
	want := []string{
		"handlers/user/new.go", "handlers/user/types.go",
		"routers/user/new.go", "routers/user/routes.go", "routers/user/types.go",
		"views/user/html.templ", "views/user/types.go", "views/user/xml.go",
		"handlers/user/list_users.go", "handlers/user/list_users_test.go", "handlers/user/get_user.go", "handlers/user/get_user_test.go",
	}
	if !slices.Equal(report.Created, want) || len(plan.RouteLines) != 0 {
		t.Errorf("created %v, routes %v", report.Created, plan.RouteLines)
	}
	requireText(t, root, "routers/user/routes.go", `app.Use("/users", conventions.Negotiate(fiber.MIMETextHTML, fiber.MIMEApplicationXML, fiber.MIMETextXML), conventions.Public)`,
		`app.Get("/users", router.handlers.User.ListUsers)`, `app.Get("/users/:id", router.handlers.User.GetUser)`)
}

func TestExistingResourceKeepsHandWrittenCode(t *testing.T) {
	root := t.TempDir()
	apply(t, newRequest(t, root, []models.Format{models.JSON}, "get_user"))
	handwritten := "package user\n\nimport \"demo/types\"\n\nfunc New(deps types.Deps) UserHandler {\n\tprepare()\n\treturn UserHandler{GetUser: getUser(deps)}\n}\n"
	if err := os.WriteFile(filepath.Join(root, "handlers/user/new.go"), []byte(handwritten), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, report := apply(t, newRequest(t, root, []models.Format{models.JSON, models.XML}, "get_user", "archive"))
	if !slices.Equal(plan.RouteLines, []string{`app.Post("/users/:id/archive", router.handlers.User.Archive)`}) {
		t.Errorf("routes %v", plan.RouteLines)
	}
	if !slices.Equal(report.Skipped, []string{"handlers/user/get_user.go", "handlers/user/get_user_test.go"}) || slices.Contains(report.Updated, "routers/user/routes.go") {
		t.Errorf("report %+v", report)
	}
	if !slices.Equal(plan.Unlisted, []string{"fiber.MIMEApplicationXML, fiber.MIMETextXML"}) {
		t.Errorf("formats to add %v", plan.Unlisted)
	}
	requireText(t, root, "handlers/user/new.go", "prepare()", "GetUser: getUser(deps),", "archive(deps),")
	requireText(t, root, "handlers/user/types.go", "GetUser fiber.Handler", "Archive fiber.Handler")
	requireText(t, root, "views/user/types.go", `import "encoding/xml"`, "ShowData", "ArchiveDocument")
	requireText(t, root, "views/user/json.go", "ShowJSON", "ArchiveJSON")
	requireText(t, root, "views/user/xml.go", "ArchiveXML")
}

func TestRepeatingAnActionChangesNothing(t *testing.T) {
	root := t.TempDir()
	request := newRequest(t, root, []models.Format{models.HTML, models.JSON}, "get_user")
	apply(t, request)
	_, report := apply(t, request)
	if len(report.Created)+len(report.Updated)+len(report.Overwritten) != 0 {
		t.Errorf("report %+v", report)
	}
}

func TestConflictsAreRejected(t *testing.T) {
	root := t.TempDir()
	formats := []models.Format{models.JSON}
	if _, err := newRequest(t, root, formats, "show", "get_user").Plan(); !errors.Is(err, ErrDuplicateView) {
		t.Errorf("same request: %v", err)
	}
	apply(t, newRequest(t, root, formats, "get_user"))
	if _, err := newRequest(t, root, formats, "show").Plan(); !errors.Is(err, ErrDuplicateView) {
		t.Errorf("existing view: %v", err)
	}
	request := newRequest(t, root, formats, "search", "archive")
	request.Route = &models.Route{Method: "GET", Path: "/users/search"}
	if _, err := request.Plan(); !errors.Is(err, ErrRouteForMany) {
		t.Errorf("route for many: %v", err)
	}
}

func TestSkippingViewsAndRoutes(t *testing.T) {
	root := t.TempDir()
	request := newRequest(t, root, nil, "get_user")
	request.SkipRoutes = true
	plan, report := apply(t, request)
	if !slices.Equal(report.Created, []string{"handlers/user/new.go", "handlers/user/types.go", "handlers/user/get_user.go", "handlers/user/get_user_test.go"}) {
		t.Errorf("created %v", report.Created)
	}
	if !slices.Equal(plan.RouteLines, []string{`app.Get("/users/:id", conventions.Public, router.handlers.User.GetUser)`}) {
		t.Errorf("routes %v", plan.RouteLines)
	}
}

func TestRoutesOutsideTheirGroupDeclareTheirAccess(t *testing.T) {
	root := t.TempDir()
	apply(t, newRequest(t, root, nil, "get_user"))
	requireText(t, root, "routers/user/routes.go", `app.Get("/users/:id", conventions.Public, router.handlers.User.GetUser)`)

	for path, want := range map[string]string{
		"/login":        `app.Post("/login", conventions.Public, router.handlers.User.Login)`,
		"/usersearch":   `app.Post("/usersearch", conventions.Public, router.handlers.User.Login)`,
		"/users/search": `app.Post("/users/search", router.handlers.User.Login)`,
	} {
		root := t.TempDir()
		request := newRequest(t, root, []models.Format{models.JSON}, "login")
		request.Route = &models.Route{Method: "POST", Path: path}
		apply(t, request)
		requireText(t, root, "routers/user/routes.go", want)
	}
}

func TestRoutesWithoutARouterDeclareTheirAccess(t *testing.T) {
	root := t.TempDir()
	first := newRequest(t, root, []models.Format{models.JSON}, "get_user")
	first.SkipRoutes = true
	apply(t, first)
	plan, _ := apply(t, newRequest(t, root, []models.Format{models.JSON}, "archive"))
	if !slices.Equal(plan.RouteLines, []string{`app.Post("/users/:id/archive", conventions.Public, router.handlers.User.Archive)`}) {
		t.Errorf("routes %v", plan.RouteLines)
	}
}

func TestNewRoutesFollowTheGroupsOfTheRouter(t *testing.T) {
	const inline = `app.Post("/users/:id/archive", conventions.Public, router.handlers.User.Archive)`
	const covered = `app.Post("/users/:id/archive", router.handlers.User.Archive)`
	for routes, want := range map[string]string{
		`app.Use("/users", conventions.Public)`:                              covered,
		`app.Use("/users", conventions.Negotiate("text/html"))`:              inline,
		`app.Use("/users", router.middlewares.Authentication.RequireUser)`:   covered,
		`app.Use([]string{"/people", "/users"}, conventions.Public)`:         covered,
		`app.Use(conventions.Public)`:                                        covered,
		`app.Use("/people", conventions.Public)`:                             inline,
		`app.Use("/users/:id/archive/all", conventions.Public)`:              inline,
		`app.Use(adminPath, conventions.Public)`:                             inline,
		`app.Use("/x"+adminPath, conventions.Public)`:                        inline,
		`app.Use(conventions.Negotiate("text/html"), conventions.Public)`:    covered,
		`app.Use(router.middlewares.Logging.LogRequest, conventions.Public)`: covered,
		`app.Group("/x").Use("/users", conventions.Public)`:                  inline,
	} {
		root := t.TempDir()
		apply(t, newRequest(t, root, []models.Format{models.JSON}, "get_user"))
		writeHandlers(t, root, map[string]string{"routers/user/routes.go": "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\t" + routes + "\n}\n"})
		if plan, _ := apply(t, newRequest(t, root, []models.Format{models.JSON}, "archive")); !slices.Equal(plan.RouteLines, []string{want}) {
			t.Errorf("%s: got %v", routes, plan.RouteLines)
		}
	}
}

func TestRemovalReportsEditedFiles(t *testing.T) {
	root := t.TempDir()
	request := newRequest(t, root, []models.Format{models.HTML}, "get_user")
	plan, report := apply(t, request)
	lock := lockfile.Lock{}
	lock.Record(plan.Files, report.Created)
	for path, content := range map[string]string{
		"routers/user/routes.go":        "package user\n",
		"handlers/user/helper.go":       "package user\n",
		"views/user/html_templ.go":      "package user\n",
		"handlers/order/survives.go":    "package order\n",
		"views/user/nested/deep/own.go": "package deep\n",
	} {
		target := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	removal, err := PlanRemoval(root, request.Resource.Name(), Paths(request.Resource), lock)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removal.Edited, []string{"handlers/user/helper.go", "views/user/nested/deep/own.go", "routers/user/routes.go"}) {
		t.Errorf("edited %v", removal.Edited)
	}
	if err := removal.Apply(root); err != nil {
		t.Fatal(err)
	}
	requireText(t, root, "handlers/order/survives.go", "package order")
	if _, err := PlanRemoval(root, request.Resource.Name(), Paths(request.Resource), lock); !errors.Is(err, ErrNotFound) {
		t.Errorf("second removal: %v", err)
	}
}

func TestTestsOfExistingActionsFollowTheirRouteAndHandler(t *testing.T) {
	root := t.TempDir()
	formats := []models.Format{models.HTML, models.JSON}
	const plain = "conventions.Render(conventions.JSON(1))"
	const reads = "deps.Models.Users(); " + plain
	bodies := map[string]string{
		"Search": "conventions.Render(conventions.HTML(1), conventions.JSON(1))", "GetUser": reads, "CreateUser": reads, "ExportCSV": plain,
		"Open": plain, "Archive": plain, "Edited": plain, "Unrouted": plain, "Grouped": plain, "Guarded": plain, "Unchecked": reads, "Checked": "conventions.CheckAccept(); " + reads,
	}
	fields, values := []string{"Login fiber.Handler"}, []string{"Login: startSession(deps)"}
	contents := map[string]string{
		"handlers/user/session.go":      "package user\n\nfunc startSession() { " + plain + " }\n",
		"handlers/user/archive_test.go": "package user\n\nfunc TestArchiveKeepsTheRecord(t *testing.T) {}\n",
		"routers/user/routes.go": `package user

func (router UserRouter) Register(app fiber.Router) {
	app.Get("/people/search", router.middlewares.Logging.LogRequest, router.handlers.User.Search)
	app.Get("/users/:id", conventions.Negotiate("text/html"), router.handlers.User.GetUser)
	app.Post("/users", conventions.Negotiate("text/html"), router.handlers.User.CreateUser)
	app.Post("/login", router.handlers.User.Login)
	app.Get("/open", conventions.Public, router.handlers.User.Open)
	app.Get("/users.csv", router.handlers.User.ExportCSV)
	app.Get("/edited", router.handlers.User.Edited)
	app.Get("/unchecked/:id", router.handlers.User.Unchecked)
	app.Get("/checked/:id", router.handlers.User.Checked)
	app.Get("/guarded", router.middlewares.Login.Require, router.handlers.User.Guarded)
	api := app.Group("/api")
	api.Get("/grouped", router.handlers.User.Grouped)
}
`,
	}
	filenames := map[string]string{"GetUser": "get_user", "CreateUser": "create_user", "ExportCSV": "export_csv"}
	names := []string{"login"}
	for _, field := range slices.Sorted(maps.Keys(bodies)) {
		function, name := strings.ToLower(field[:1])+field[1:], filenames[field]
		if name == "" {
			name = strings.ToLower(field)
		}
		if field == "ExportCSV" {
			function = "exportCSV"
		}
		names, fields, values = append(names, name), append(fields, field+" fiber.Handler"), append(values, field+": "+function+"(deps)")
		contents["handlers/user/"+name+".go"] = "package user\n\nfunc " + function + "() { " + bodies[field] + " }\n"
	}
	contents["handlers/user/types.go"] = "package user\n\ntype UserHandler struct {\n\t" + strings.Join(fields, "\n\t") + "\n}\n"
	contents["handlers/user/new.go"] = "package user\n\nfunc New(deps types.Deps) UserHandler {\n\treturn UserHandler{" + strings.Join(values, ", ") + "}\n}\n"
	writeHandlers(t, root, contents)
	writeHandlers(t, root, map[string]string{"handlers/user/edited.go": "package user\n\nfunc edited() { conventions.Render(ctx.Status(201), conventions.JSON(1)) }\n"})

	plan, report := apply(t, newRequest(t, root, formats, names...))
	if len(report.Created) != len(names)-1 || slices.Contains(report.Created, "handlers/user/archive_test.go") || slices.Contains(report.Created, "handlers/user/login.go") || len(report.Updated) > 0 || len(plan.RouteLines) > 0 {
		t.Errorf("report %+v, routes %v", report, plan.RouteLines)
	}
	for name, text := range map[string]string{
		"search":      `app.Send("GET", "/people/search", conventionstest.HTML).Expect(200)`,
		"get_user":    `app.Send("GET", "/users/1", conventionstest.JSON).Expect(404)`,
		"create_user": `app.Send("POST", "/users", conventionstest.JSON).Expect(400)`,
		"checked":     `app.Send("GET", "/checked/1", conventionstest.JSON).Expect(404)`,
		"login":       `app.Send("POST", "/login", conventionstest.JSON).Expect(200)`,
		"open":        `app.Send("GET", "/open", conventionstest.JSON).Expect(200)`,
		"export_csv":  "func TestExportCSV(t *testing.T) {\n\tapp := ",
		"edited":      `t.Skip("write a test for Edited with conventionstest")`,
		"unrouted":    `t.Skip("write a test for Unrouted with conventionstest")`,
		"grouped":     `t.Skip("write a test for Grouped with conventionstest")`,
		"guarded":     `t.Skip("write a test for Guarded with conventionstest")`,
		"unchecked":   `app.Send("GET", "/unchecked/1", conventionstest.JSON).Expect(404)`,
	} {
		requireText(t, root, "handlers/user/"+name+"_test.go", text)
	}
	source, err := os.ReadFile(filepath.Join(root, "handlers/user/get_user_test.go"))
	if err != nil || strings.Contains(string(source), "conventionstest.HTML") {
		t.Errorf("a format the handler doesn't render is tested: %v\n%s", err, source)
	}
	if source, err = os.ReadFile(filepath.Join(root, "handlers/user/unchecked_test.go")); err != nil || strings.Contains(string(source), "406") {
		t.Errorf("a format is refused before the handler checks it: %v\n%s", err, source)
	}
	requireText(t, root, "handlers/user/checked_test.go", `app.Send("GET", "/checked/1", "image/png").Expect(406)`)
	request := newRequest(t, root, formats, "export_csv", "login", "guarded", "unrouted")
	request.Overwrite = true
	forced, err := request.Plan()
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]string{}
	for _, file := range forced.Files {
		written[file.Path] = string(file.Content)
	}
	for _, name := range []string{"guarded", "unrouted"} {
		if !strings.Contains(written["handlers/user/"+name+"_test.go"], "t.Skip(") {
			t.Errorf("--force guesses what %s answers:\n%s", name, written["handlers/user/"+name+"_test.go"])
		}
	}
	if handler := written["handlers/user/export_csv.go"]; !strings.Contains(handler, "func exportCSV(") || !strings.Contains(handler, "views.ExportCSVData") || written["handlers/user/login.go"] != "" {
		t.Errorf("--force writes %v", written)
	}
}

func TestActionsWithoutTheirOwnHandlerFile(t *testing.T) {
	root := t.TempDir()
	formats := []models.Format{models.HTML, models.JSON}
	writeHandlers(t, root, map[string]string{
		"handlers/user/types.go": "package user\n\ntype UserHandler struct {\n\tArchive, Login, Inline, Unset fiber.Handler\n}\n",
		"handlers/user/new.go":   "package user\n\nfunc New(deps types.Deps) UserHandler {\n\treturn UserHandler{Archive: archive(deps), Login: limiter.Wrap(login(deps)), Inline: func(ctx fiber.Ctx) error { return nil }}\n}\n",
		"routers/user/routes.go": "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\tapp.Post(\"/users/:id/archive\", router.handlers.User.Archive)\n\tapp.Post(\"/login\", router.handlers.User.Login)\n\tapp.Get(\"/inline\", router.handlers.User.Inline)\n\tapp.Get(\"/unset\", router.handlers.User.Unset)\n}\n",
	})
	_, report := apply(t, newRequest(t, root, formats, "archive", "login", "inline", "unset"))
	want := []string{"handlers/user/archive.go", "handlers/user/archive_test.go", "handlers/user/login_test.go", "handlers/user/inline_test.go", "handlers/user/unset_test.go"}
	if slices.Sort(report.Created); !slices.Equal(report.Created, slices.Sorted(slices.Values(want))) {
		t.Errorf("created %v", report.Created)
	}
	requireText(t, root, "handlers/user/archive.go", "func archive(", "conventions.HTML(", "conventions.JSON(")
	requireText(t, root, "handlers/user/archive_test.go", `app.Send("POST", "/users/1/archive", conventionstest.HTML).Expect(200)`)
	for _, name := range []string{"login", "inline", "unset"} {
		requireText(t, root, "handlers/user/"+name+"_test.go", "t.Skip(")
	}
}

func TestDeclarationsThatExistAreLeftOut(t *testing.T) {
	const source = "package demo\n\nimport (\n\t\"encoding/xml\"\n\n\t\"github.com/gofiber/fiber/v3\"\n)\n\ntype Document struct {\n\tName xml.Name\n}\n\nfunc (document Document) Title() string { return \"\" }\n\nfunc New() *fiber.App { return fiber.New() }\n"
	const page = "package demo\n\nimport (\n\t\"net/http\"\n\n\t\"demo/views/components\"\n)\n\ntempl Show() {\n\t{ http.StatusText(404) }\n}\n\ntempl page() {\n\t@components.Page() {\n\t}\n}\n"
	for _, test := range []struct {
		filename, source string
		known            []string
		keeps, drops     []string
	}{
		{"new.go", source, []string{"Other"}, []string{source}, nil},
		{"new.go", source, []string{"Document"}, []string{"func New()", "fiber/v3"}, []string{"Document", "encoding/xml"}},
		{"new.go", source, []string{"New"}, []string{"Document struct", "Title()", "encoding/xml"}, []string{"func New()", "fiber"}},
		{"new.go", source, []string{"New", "Document"}, nil, []string{"package"}},
		{"page.templ", page, []string{"page"}, []string{"templ Show()", "net/http"}, []string{"templ page()", "components"}},
		{"page.templ", page, []string{"Show"}, []string{"templ page()", "demo/views/components"}, []string{"templ Show()", "net/http"}},
		{"page.templ", page, []string{"Show", "page"}, nil, []string{"package"}},
	} {
		content, err := WithoutDeclarations(test.filename, []byte(test.source), test.known)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range test.keeps {
			if !strings.Contains(string(content), text) {
				t.Errorf("without %v, %q is missing:\n%s", test.known, text, content)
			}
		}
		for _, text := range test.drops {
			if strings.Contains(string(content), text) {
				t.Errorf("without %v, %q is left:\n%s", test.known, text, content)
			}
		}
	}
	names := DeclaredNames("demo.go", []byte("package demo\n\ntype (\n\tA struct{}\n\tB struct{}\n)\n\nvar C, D = 1, 2\n\nfunc E() {}\n"))
	if !slices.Equal(names, []string{"A", "B", "C", "D", "E"}) {
		t.Errorf("declared %v", names)
	}
}

func writeHandlers(t *testing.T, root string, contents map[string]string) {
	t.Helper()
	lock, err := lockfile.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(lock) == 0 {
		var files []models.File
		for name, content := range contents {
			files = append(files, models.File{Path: name, Content: []byte(content)})
		}
		lock.Record(files, slices.Collect(maps.Keys(contents)))
		if err := lock.Save(root); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range contents {
		target := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHandlersAskForASignedInUserWhenPeopleCanSignIn(t *testing.T) {
	const signedIn, signedOut = "typestest.NewSignedInDeps()", `.AsksToSignIn("/sign-in")`
	root := t.TempDir()
	request := newRequest(t, root, []models.Format{models.JSON}, "get_user")
	request.RequiresUser = true
	apply(t, request)
	requireText(t, root, "routers/user/routes.go", `app.Use("/users", conventions.Negotiate(fiber.MIMEApplicationJSON), router.middlewares.Authentication.RequireUser)`, `app.Get("/users/:id", router.handlers.User.GetUser)`)
	requireText(t, root, "handlers/user/get_user_test.go", signedIn, signedOut)

	bare := newRequest(t, t.TempDir(), nil, "get_user")
	bare.RequiresUser = true
	apply(t, bare)
	requireText(t, bare.Root, "routers/user/routes.go", `app.Get("/users/:id", router.middlewares.Authentication.RequireUser, router.handlers.User.GetUser)`)
	requireText(t, bare.Root, "handlers/user/get_user_test.go", signedIn, signedOut)

	for group, isSignedIn := range map[string]bool{"conventions.Public": false, "router.middlewares.Authentication.RequireUser": true, "router.middlewares.Logging.LogRequest": true} {
		writeHandlers(t, root, map[string]string{"routers/user/routes.go": "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\tapp.Use(\"/users\", " + group + ")\n\tapp.Get(\"/users/:id\", router.handlers.User.GetUser)\n}\n"})
		added := newRequest(t, root, []models.Format{models.JSON}, "archive")
		added.RequiresUser = true
		files, err := added.Plan()
		if err != nil {
			t.Fatal(err)
		}
		test := string(files.Files[slices.IndexFunc(files.Files, func(file models.File) bool { return strings.HasSuffix(file.Path, "archive_test.go") })].Content)
		if strings.Contains(test, signedIn) != isSignedIn || strings.Contains(test, signedOut) != isSignedIn {
			t.Errorf("under %s:\n%s", group, test)
		}
	}
}

func TestExistingActionsForSignedInPeopleGetFullTests(t *testing.T) {
	for canSignIn, want := range map[bool]string{true: "typestest.NewSignedInDeps()", false: "t.Skip("} {
		root := t.TempDir()
		request := newRequest(t, root, []models.Format{models.JSON}, "get_user")
		plan, report := apply(t, request)
		lock := lockfile.Lock{}
		lock.Record(plan.Files, report.Created)
		if err := lock.Save(root); err != nil {
			t.Fatal(err)
		}
		writeHandlers(t, root, map[string]string{"routers/user/routes.go": "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\tapp.Get(\"/users/:id\", router.middlewares.Authentication.RequireUser, router.handlers.User.GetUser)\n}\n"})
		if err := os.Remove(filepath.Join(root, "handlers/user/get_user_test.go")); err != nil {
			t.Fatal(err)
		}
		request.RequiresUser = canSignIn
		apply(t, request)
		requireText(t, root, "handlers/user/get_user_test.go", want)
	}
}

func TestSignedOutTestsNeverCountAsTestsOfOtherActions(t *testing.T) {
	for _, name := range []string{"sign", "sign_in", "ask", "out"} {
		root := t.TempDir()
		for _, action := range []string{"index", name} {
			request := newRequest(t, root, []models.Format{models.JSON}, action)
			request.RequiresUser = true
			apply(t, request)
		}
		if _, err := os.Stat(filepath.Join(root, "handlers/user", name+"_test.go")); err != nil {
			t.Errorf("%s got no test: %v", name, err)
		}
	}
}

func TestExistingActionsFollowOnlyTheGroupsOfTheirPath(t *testing.T) {
	const signedIn, signedOut, skipped = "typestest.NewSignedInDeps()", "typestest.NewDeps()", "t.Skip("
	const requireUser = "router.middlewares.Authentication.RequireUser"
	for groups, want := range map[string]string{
		`app.Use("/users", conventions.Public); app.Use("/users/admin", ` + requireUser + `)`:           signedOut,
		`app.Use("/users", ` + requireUser + `); app.Use("/people", conventions.Public)`:                signedIn,
		`app.Use([]string{"/people", "/users"}, ` + requireUser + `)`:                                   signedIn,
		`app.Use(` + requireUser + `)`:                                                                  signedIn,
		`app.Use("/people", custom); app.Use("/users", conventions.Public)`:                             signedOut,
		`app.Use("/users", custom)`:                                                                     skipped,
		`app.Use(custom)`:                                                                               skipped,
		`app.Use("/users/*", ` + requireUser + `)`:                                                      signedIn,
		`app.Use("/users/*", conventions.Public)`:                                                       signedOut,
		`app.Use("/users/*", custom)`:                                                                   skipped,
		`app.Use(` + requireUser + `, "/people")`:                                                       signedOut,
		`app.Use(` + requireUser + `, "/users")`:                                                        signedIn,
		`app.Use(` + requireUser + `, prefix)`:                                                          skipped,
		`app.Use("/users/:id", ` + requireUser + `)`:                                                    signedIn,
		`app.Use("/users/:id<int>", ` + requireUser + `)`:                                               skipped,
		`app.Use("/:any", ` + requireUser + `)`:                                                         skipped,
		`app.Use("/users/+", custom)`:                                                                   skipped,
		`app.Use("/people/:id", custom); app.Use("/users", conventions.Public)`:                         signedOut,
		`app.Use("/people/*", ` + requireUser + `)`:                                                     signedOut,
		`app.Use([]string{"/people/*", "/users"}, ` + requireUser + `)`:                                 signedIn,
		`app.Use(adminPath, ` + requireUser + `)`:                                                       skipped,
		`app.Use([]string{adminPath}, ` + requireUser + `)`:                                             skipped,
		`if isPrivate { app.Use("/users", ` + requireUser + `) }`:                                       skipped,
		`api := app.Group("/api"); api.Use(` + requireUser + `); app.Use("/users", conventions.Public)`: skipped,
	} {
		root := t.TempDir()
		request := newRequest(t, root, []models.Format{models.JSON}, "get_user")
		request.RequiresUser = true
		plan, report := apply(t, request)
		lock := lockfile.Lock{}
		lock.Record(plan.Files, report.Created)
		if err := lock.Save(root); err != nil {
			t.Fatal(err)
		}
		writeHandlers(t, root, map[string]string{"routers/user/routes.go": "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\t" + groups + "\n\tapp.Get(\"/users/:id\", router.handlers.User.GetUser)\n}\n"})
		if err := os.Remove(filepath.Join(root, "handlers/user/get_user_test.go")); err != nil {
			t.Fatal(err)
		}
		apply(t, request)
		content, err := os.ReadFile(filepath.Join(root, "handlers/user/get_user_test.go"))
		if err != nil || !strings.Contains(string(content), want) || strings.Contains(string(content), signedIn) != (want == signedIn) {
			t.Errorf("%s: want %s, %v\n%s", groups, want, err, content)
		}
	}
}

func TestAWildcardAlsoCoversTheCollection(t *testing.T) {
	for middleware, want := range map[string]string{"conventions.Public": "typestest.NewDeps()", "router.middlewares.Authentication.RequireUser": "typestest.NewSignedInDeps()", "custom": "t.Skip("} {
		for _, path := range []string{"/users/*", "/*"} {
			root := t.TempDir()
			request := newRequest(t, root, []models.Format{models.JSON}, "list_users")
			request.RequiresUser = true
			plan, report := apply(t, request)
			lock := lockfile.Lock{}
			lock.Record(plan.Files, report.Created)
			if err := lock.Save(root); err != nil {
				t.Fatal(err)
			}
			writeHandlers(t, root, map[string]string{"routers/user/routes.go": "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\tapp.Use(\"" + path + "\", " + middleware + ")\n\tapp.Get(\"/users\", router.handlers.User.ListUsers)\n}\n"})
			if err := os.Remove(filepath.Join(root, "handlers/user/list_users_test.go")); err != nil {
				t.Fatal(err)
			}
			apply(t, request)
			requireText(t, root, "handlers/user/list_users_test.go", want)
		}
	}
}
