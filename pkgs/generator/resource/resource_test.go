package resource

import (
	"errors"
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
	requireText(t, root, "routers/user/routes.go",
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
	if len(plan.RouteLines) != 1 {
		t.Errorf("routes %v", plan.RouteLines)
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
	apply(t, newRequest(t, root, []models.Format{models.HTML, models.JSON}, "search", "get_user", "create_user", "archive", "ping"))
	for path, content := range map[string]string{
		"routers/user/routes.go":        "package user\n\nfunc (router UserRouter) Register(app fiber.Router) {\n\tapp.Get(\"/people/search\", router.middlewares.Logging.LogRequest, router.handlers.User.Search)\n\tapp.Get(\"/users/:id\", router.handlers.User.GetUser)\n\tapp.Post(\"/users\", router.handlers.User.CreateUser)\n}\n",
		"handlers/user/get_user.go":     "package user\n\nvar _ = deps.Models.Users().FindByID\n",
		"handlers/user/create_user.go":  "package user\n\nvar _ = deps.Models.Users().Create\n",
		"handlers/user/render.go":       "package user\n\nvar _ = conventions.JSON(1)\n",
		"handlers/user/ping.go":         "package user\n",
		"handlers/user/archive_test.go": "",
		"handlers/user/user_test.go":    "package user\n\nfunc TestArchiveKeepsTheRecord(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"search", "get_user", "create_user", "archive", "ping"} {
		if err := os.Remove(filepath.Join(root, "handlers/user", name+"_test.go")); err != nil {
			t.Fatal(err)
		}
	}
	_, report := apply(t, newRequest(t, root, []models.Format{models.HTML, models.JSON}, "search", "get_user", "create_user", "archive", "ping"))
	want := []string{"handlers/user/search_test.go", "handlers/user/get_user_test.go", "handlers/user/create_user_test.go", "handlers/user/ping_test.go"}
	if !slices.Equal(report.Created, want) || len(report.Updated) > 0 {
		t.Errorf("report %+v", report)
	}
	requireText(t, root, "handlers/user/search_test.go", `app.Send("GET", "/people/search", conventionstest.HTML).Expect(200)`)
	requireText(t, root, "handlers/user/get_user_test.go", `app.Send("GET", "/users/1", conventionstest.JSON).Expect(404)`)
	requireText(t, root, "handlers/user/create_user_test.go", `app.Send("POST", "/users", conventionstest.JSON).Expect(400)`)
	source, err := os.ReadFile(filepath.Join(root, "handlers/user/get_user_test.go"))
	if err != nil || strings.Contains(string(source), "conventionstest.HTML") {
		t.Errorf("a format the handler doesn't render is tested: %v\n%s", err, source)
	}
}
