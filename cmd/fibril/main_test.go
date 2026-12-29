package main

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func execute(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	command := newRootCommand()
	command.SetArgs(args)
	command.SetIn(strings.NewReader(input))
	command.SetOut(&output)
	command.SetErr(&output)
	err := command.ExecuteContext(t.Context())
	return output.String(), err
}

func seedProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, content := range map[string]string{
		"fibril.json":           `{"formats": ["json"]}`,
		"go.mod":                "module demo\n\ngo 1.27.5\n",
		"Makefile":              "lint:\n\t@exit 7\n",
		"handlers/user/user.go": "package user\n",
	} {
		writeSeed(t, root, path, content)
	}
	t.Chdir(filepath.Join(root, "handlers"))
	return root
}

func seedDatabaseProject(t *testing.T) string {
	t.Helper()
	root := seedProject(t)
	writeSeed(t, root, "fibril.json", `{"formats": ["json"], "db": "mongo"}`)
	return root
}

func writeSeed(t *testing.T, root, name, content string) {
	t.Helper()
	target := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	output, err := execute(t, "", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"new", "generate", "destroy", "server", "routes", "lint", "doctor", "version", "db:migrate", "db:rollback", "db:status", "--dry-run", "--force"} {
		if !strings.Contains(output, name) {
			t.Errorf("help misses %s", name)
		}
	}
}

func TestProjectCommandsExplainMissingProject(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"g", "handler", "user", "show"}, {"d", "handler", "user"}, {"s"}, {"routes"}, {"lint"}} {
		if _, err := execute(t, "", args...); err == nil || !strings.Contains(err.Error(), "fibril new") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}

func TestGenerateAndDestroyListTheirKinds(t *testing.T) {
	for command, kinds := range map[string][]string{"generate": {"handler", "resource", "model", "migration", "mailer", "auth"}, "destroy": {"handler", "resource", "model", "mailer"}} {
		output, err := execute(t, "", command, "--help")
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range kinds {
			if !strings.Contains(output, "\n  "+kind) {
				t.Errorf("%s misses %s", command, kind)
			}
		}
	}
}

func TestDatabaseCommandsExplainMissingDatabase(t *testing.T) {
	seedProject(t)
	for _, args := range [][]string{
		{"g", "resource", "invoice", "title"}, {"g", "model", "invoice", "title"}, {"g", "migration", "backfill"},
		{"d", "resource", "invoice"}, {"d", "model", "invoice"}, {"db:migrate"}, {"db:rollback"}, {"db:status"},
	} {
		if _, err := execute(t, "", args...); err == nil || !strings.Contains(err.Error(), "--db mongo") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}

func TestSkipModelNeedsAModel(t *testing.T) {
	seedDatabaseProject(t)
	if _, err := execute(t, "", "g", "resource", "ghost", "--skip-model"); err == nil || !strings.Contains(err.Error(), "no Ghost model") {
		t.Errorf("got %v", err)
	}
}

func TestResourcesNeverReplaceOrMixWithOtherFiles(t *testing.T) {
	for existing, flags := range map[string][]string{
		"handlers/order/types.go":       nil,
		"views/order/types.go":          nil,
		"routers/order/routes.go":       nil,
		"pkgs/models/orders/types.go":   nil,
		"handlers/order/list_orders.go": {"--skip-model"},
	} {
		root := seedDatabaseProject(t)
		for _, name := range []string{"pkgs/models/orders/notes.go", existing} {
			writeSeed(t, root, name, "package order\n")
		}
		output, err := execute(t, "", append([]string{"g", "resource", "order", "title"}, flags...)...)
		if err == nil || !strings.Contains(err.Error(), existing+" exists and is different") {
			t.Errorf("%s: %v\n%s", existing, err, output)
		}
		for _, unwanted := range []string{"handlers/order/render.go", "pkgs/mongo/orders.go"} {
			if _, err := os.Stat(filepath.Join(root, unwanted)); err == nil {
				t.Errorf("%s: %s was written", existing, unwanted)
			}
		}
	}
}

func TestDestroyResourceRefusesHalfAResource(t *testing.T) {
	for existing, want := range map[string]string{
		"pkgs/models/movies/types.go": "fibril d model movie",
		"handlers/movie/types.go":     "fibril d handler movie",
	} {
		root := seedDatabaseProject(t)
		writeSeed(t, root, existing, "package movie\n")
		if _, err := execute(t, "", "d", "resource", "movies", "--force"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", existing, err)
		}
		if _, err := os.Stat(filepath.Join(root, existing)); err != nil {
			t.Errorf("%s was deleted", existing)
		}
	}
}

func TestGeneratedModelsAreFoundUnderTheSameNames(t *testing.T) {
	for _, name := range []string{"invoice", "api_url", "a_b_test", "watcher_ids", "HTTPSSHKey", "x_y", "web2_app", "movies", "status", "news", "company_sku", "id_s"} {
		model, err := schema.NewModel(name, "", nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		files, err := scaffold.Model{Model: model, Module: "demo"}.Files()
		if err != nil {
			t.Fatal(err)
		}
		declaration := slices.IndexFunc(files, func(file models.File) bool { return path.Base(file.Path) == "types.go" })
		found, err := roots.ParseModel(model.Package, model.Name, files[declaration].Content)
		if err != nil || found.Plural() != model.Plural || inflect.Joined(inflect.Plural(found.Type)) != model.Package {
			t.Errorf("%s: generated %+v, found %+v, %v", name, model, found, err)
		}
		referring, err := schema.NewModel("order", "", []string{name + ":ref"})
		if err != nil || referring.References()[0].Target != model.Name {
			t.Errorf("%s: a reference looks for %+v, not %s", name, referring.References(), model.Name)
		}
	}
}

func TestForceNamesTheFilesItKeepsAndTheOnesThatUseTheModel(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "pkgs/models/orders/types.go", "package orders\n")
	writeSeed(t, root, "handlers/order/archive.go", "package order\n")
	writeSeed(t, root, "handlers/report/orders.go", "package report\n\nimport \"demo/pkgs/models/orders\"\n")
	output, err := execute(t, "", "g", "resource", "order", "title", "--force", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{"still compile:\n  handlers/order/archive.go\n", "still compile:\n  handlers/report/orders.go\n"} {
		if !strings.Contains(output, wanted) {
			t.Errorf("misses %q:\n%s", wanted, output)
		}
	}
	output, err = execute(t, "", "g", "model", "order", "title", "--force", "--dry-run")
	if err != nil || !strings.Contains(output, "still compile:\n  handlers/report/orders.go\n") {
		t.Errorf("model: %v\n%s", err, output)
	}
}

func TestForceRefusesToDeleteEditedFiles(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "handlers/order/references.go", "package order\n")
	_, err := execute(t, "", "g", "resource", "order", "title", "--force")
	if err == nil || !strings.Contains(err.Error(), "handlers/order/references.go, but it has your changes") {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "pkgs/models/orders")); err == nil {
		t.Error("files were written")
	}
}

func TestResourcesWithPagesNeedTemplAndTheComponents(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "fibril.json", `{"formats": ["html", "json"], "db": "mongo"}`)
	_, err := execute(t, "", "g", "resource", "order", "title")
	if err == nil || !strings.Contains(err.Error(), "go get -tool github.com/a-h/templ/cmd/templ") || !strings.Contains(err.Error(), templDirective) {
		t.Errorf("got %v", err)
	}
	if isFolder(root, "pkgs", "models", "orders") || isFolder(root, "views") {
		t.Error("files were written")
	}
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	writeSeed(t, root, "go.mod", string(module)+"\ntool github.com/a-h/templ/cmd/templ\n")
	output, err := execute(t, "", "g", "resource", "order", "title", "--dry-run")
	if err != nil || !strings.Contains(output, "create  views/components/layout.templ\n") {
		t.Errorf("the components are missing: %v\n%s", err, output)
	}
	writeSeed(t, root, "views/components/layout.templ", "package components\n")
	output, err = execute(t, "", "g", "resource", "order", "title", "--dry-run")
	if err != nil || strings.Count(output, "views/components") != 1 || !strings.Contains(output, "create  views/components/page.templ\n") {
		t.Errorf("components of an older project: %v\n%s", err, output)
	}
	writeSeed(t, root, "views/components/own.templ", "package components\n\ntempl Page(title string) {\n}\n")
	output, err = execute(t, "", "g", "resource", "order", "title", "--dry-run")
	if err != nil || strings.Contains(output, "views/components") {
		t.Errorf("the components were written again: %v\n%s", err, output)
	}
}

func TestOlderProjectsGetTheSharedAppOnce(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() {}\n")
	output, err := execute(t, "", "g", "resource", "order", "title", "--dry-run")
	for _, want := range []string{"create  routers/app.go\n", "create  types/typestest/deps.go\n", "create  views/errorpages/json.go\n", "  app := routers.NewApp(deps)"} {
		if err != nil || !strings.Contains(output, want) {
			t.Errorf("missing %q: %v\n%s", want, err, output)
		}
	}
	output, err = execute(t, "", "g", "resource", "order", "title", "--skip-tests", "--dry-run")
	if err != nil || strings.Contains(output, "_test.go") || strings.Contains(output, "typestest/deps.go") || !strings.Contains(output, "routers/app.go") {
		t.Errorf("--skip-tests: %v\n%s", err, output)
	}
	writeSeed(t, root, "routers/app.go", "package routers\n")
	writeSeed(t, root, "types/typestest/deps.go", "package typestest\n")
	output, err = execute(t, "", "g", "resource", "order", "title", "--dry-run")
	if err != nil || strings.Contains(output, "app.go") || strings.Contains(output, "deps.go") || strings.Contains(output, "errorpages") {
		t.Errorf("the shared files were written again: %v\n%s", err, output)
	}
}

func TestAddingHTMLAddsItsErrorPages(t *testing.T) {
	root := seedDatabaseProject(t)
	files, err := scaffold.Support{Name: "demo", Module: "demo", Formats: []models.Format{models.JSON}, Mongo: true}.Files()
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string]string{}
	for _, file := range files {
		contents[file.Path] = string(file.Content)
		writeSeed(t, root, file.Path, string(file.Content))
	}
	found := project.Project{Root: root, Module: "demo", Tools: []string{toolchain.TemplTool}}
	found.Config.Database = models.Mongo
	found.Config.Formats = []models.Format{models.JSON}
	if missing, err := missingSupport(found, nil); err != nil || len(missing) > 0 {
		t.Fatalf("a complete project gets %v, %v", missing, err)
	}
	found.Config.Formats = []models.Format{models.HTML, models.JSON, models.XML}
	missing, err := missingSupport(found, []models.File{{Path: "views/components/page.templ"}})
	if err != nil {
		t.Fatal(err)
	}
	added := map[string]string{}
	for _, file := range missing {
		added[file.Path] = string(file.Content)
	}
	app := added["routers/app.go"]
	html, json, xml := strings.Index(app, "errorpages.ShowHTML(data)"), strings.Index(app, "errorpages.ShowJSON(data)"), strings.Index(app, "errorpages.ShowXML(data)")
	if html < 0 || html > json || json > xml || !strings.Contains(added["views/errorpages/html.templ"], "@components.Page(title)") || added["views/errorpages/xml.go"] == "" {
		t.Errorf("added %v", added)
	}
	if types := added["views/errorpages/types.go"]; !strings.Contains(types, "type ShowDocument struct") || strings.Count(types, "type ShowResponse struct") != 1 {
		t.Errorf("types:\n%s", types)
	}
	writeSeed(t, root, "routers/app.go", strings.ReplaceAll(contents["routers/app.go"], errorFormatList, "return offered("))
	if missing, err = missingSupport(found, nil); err != nil || slices.ContainsFunc(missing, func(file models.File) bool { return file.Path == "routers/app.go" }) {
		t.Errorf("an app with its own shape was changed: %v", err)
	}
	command, output := newRootCommand(), &strings.Builder{}
	command.SetOut(output)
	if err := printAppHint(command, found, models.Report{}); err != nil || !strings.Contains(output.String(), "conventions.HTML(errorpages.ShowHTML(data)),") {
		t.Errorf("no line to add: %v\n%s", err, output)
	}
}

func TestYourOwnErrorPagesAreKept(t *testing.T) {
	stock := []models.Format{models.HTML, models.JSON}
	for name, test := range map[string]struct {
		app       [2]string
		formats   []models.Format
		isUpdated bool
		isHinted  bool
	}{
		"own html":                {[2]string{"errorpages.ShowHTML(data)", "errorpages.BrandedHTML(data)"}, stock, false, false},
		"own json":                {[2]string{"errorpages.ShowJSON(data)", "problemOf(data)"}, stock, false, false},
		"own html, new format":    {[2]string{"errorpages.ShowHTML(data)", "errorpages.BrandedHTML(data)"}, append(stock, models.XML), true, false},
		"renamed data":            {[2]string{"data", "shown"}, append(stock, models.XML), false, true},
		"renamed data, as before": {[2]string{"data", "shown"}, stock, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedDatabaseProject(t)
			files, err := scaffold.Support{Name: "demo", Module: "demo", Formats: stock, Mongo: true, Components: true}.Files()
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				content := string(file.Content)
				if file.Path == "routers/app.go" {
					content = strings.ReplaceAll(content, test.app[0], test.app[1])
				}
				isReplaced := strings.HasPrefix(name, "own html") && file.Path == "views/errorpages/html.templ" || name == "own json" && file.Path == "views/errorpages/json.go"
				if !isReplaced {
					writeSeed(t, root, file.Path, content)
				}
			}
			found := project.Project{Root: root, Module: "demo", Tools: []string{toolchain.TemplTool}}
			found.Config.Database, found.Config.Formats = models.Mongo, test.formats
			missing, err := missingSupport(found, []models.File{{Path: "views/components/page.templ"}})
			if err != nil {
				t.Fatal(err)
			}
			isUpdated := false
			for _, file := range missing {
				isUpdated = isUpdated || file.Path == "routers/app.go"
				if len(test.formats) == len(stock) || file.Path == "views/errorpages/html.templ" || strings.Contains(string(file.Content), "ShowHTML(") {
					t.Errorf("%s was written:\n%s", file.Path, file.Content)
				}
			}
			command, output := newRootCommand(), &strings.Builder{}
			command.SetOut(output)
			if err := printAppHint(command, found, models.Report{}); err != nil || isUpdated != test.isUpdated || strings.Contains(output.String(), "Add to the error pages") != test.isHinted {
				t.Errorf("updated %v, %v\n%s", isUpdated, err, output)
			}
		})
	}
}

func TestSharedFilesYouMovedAreNotWrittenAgain(t *testing.T) {
	stock := []models.Format{models.HTML, models.JSON}
	const response = "type ShowResponse struct {\n\tStatus  int    `json:\"status\"`\n\tMessage string `json:\"message\"`\n}\n"
	for name, test := range map[string]struct {
		moved   map[string]string
		cut     map[string]string
		formats []models.Format
		written map[string]string
	}{
		"every file": {
			moved:   map[string]string{"routers/app.go": "routers/server.go", "types/typestest/deps.go": "types/typestest/fakes.go", "views/errorpages/html.templ": "views/errorpages/pages.templ", "views/errorpages/json.go": "views/errorpages/data.go", "views/errorpages/types.go": "views/errorpages/shapes.go"},
			formats: stock,
		},
		"every file, new format": {
			moved:   map[string]string{"routers/app.go": "routers/server.go", "views/errorpages/html.templ": "views/errorpages/pages.templ", "views/errorpages/json.go": "views/errorpages/data.go", "views/errorpages/types.go": "views/errorpages/shapes.go"},
			formats: append(stock, models.XML),
			written: map[string]string{"routers/server.go": "errorpages.ShowXML(data)", "views/errorpages/xml.go": "func ShowXML(", "views/errorpages/types.go": "type ShowDocument struct"},
		},
		"one type":             {cut: map[string]string{"views/errorpages/types.go": "views/errorpages/json.go"}, formats: stock},
		"one type, new format": {cut: map[string]string{"views/errorpages/types.go": "views/errorpages/json.go"}, formats: append(stock, models.XML), written: map[string]string{"routers/app.go": "errorpages.ShowXML(data)", "views/errorpages/xml.go": "func ShowXML(", "views/errorpages/types.go": "type ShowDocument struct"}},
		"a lost file":          {moved: map[string]string{"views/errorpages/types.go": ""}, formats: stock, written: map[string]string{"views/errorpages/types.go": response}},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedDatabaseProject(t)
			files, err := scaffold.Support{Name: "demo", Module: "demo", Formats: stock, Mongo: true, Components: true}.Files()
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				target, isMoved := test.moved[file.Path]
				if !isMoved {
					target = file.Path
				}
				content := string(file.Content)
				if test.cut[file.Path] != "" {
					content = strings.Replace(content, response, "", 1)
				}
				for from, to := range test.cut {
					if to == file.Path && from != to {
						content += "\n" + response
					}
				}
				if target != "" {
					writeSeed(t, root, target, content)
				}
			}
			found := project.Project{Root: root, Module: "demo", Tools: []string{toolchain.TemplTool}}
			found.Config.Database, found.Config.Formats = models.Mongo, test.formats
			missing, err := missingSupport(found, []models.File{{Path: "views/components/page.templ"}})
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range missing {
				content := string(file.Content)
				isRepeated := len(test.formats) > len(stock) && file.Path == "views/errorpages/types.go" && strings.Contains(content, "type ShowResponse")
				if want := test.written[file.Path]; want == "" || !strings.Contains(content, want) || isRepeated {
					t.Errorf("%s was written:\n%s", file.Path, content)
				}
			}
			if len(missing) != len(test.written) {
				t.Errorf("wrote %d files, want %d", len(missing), len(test.written))
			}
		})
	}
}

func TestAResourceCanBringTheErrorPagesOfANewFormat(t *testing.T) {
	root := seedDatabaseProject(t)
	files, err := scaffold.Support{Name: "demo", Module: "demo", Formats: []models.Format{models.JSON}, Mongo: true}.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		writeSeed(t, root, file.Path, string(file.Content))
	}
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	writeSeed(t, root, "go.mod", string(module)+"\ntool github.com/a-h/templ/cmd/templ\n")
	writeSeed(t, root, "fibril.json", `{"formats": ["html", "json"], "db": "mongo"}`)
	output, err := execute(t, "", "g", "resource", "order", "title", "--dry-run")
	if err != nil || !strings.Contains(output, "create  views/errorpages/html.templ\n") || !strings.Contains(output, "update  routers/app.go\n") {
		t.Errorf("got %v\n%s", err, output)
	}
}

func TestAModelThatIsKeptOnlyGetsTestsThatFitIt(t *testing.T) {
	fields := []string{"title:string!", "lines:[]{product:string,qty:int}"}
	model, err := schema.NewModel("bill", "", fields)
	if err != nil {
		t.Fatal(err)
	}
	files, err := scaffold.Model{Model: model, Module: "demo"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	command := append([]string{"g", "model", "bill", "--dry-run"}, fields...)
	for name, edit := range map[string]func(string) string{
		"an extra type":                 func(source string) string { return source + "\ntype Extra struct{}\n" },
		"another last field":            func(source string) string { return strings.Replace(source, "\n}\n", "\n\tCode string\n}\n", 1) },
		"another last field in a group": func(source string) string { return strings.TrimSuffix(source, "}\n") + "\tCode string\n}\n" },
	} {
		root := seedDatabaseProject(t)
		for _, file := range scaffold.WithoutTests(files) {
			content := string(file.Content)
			if strings.HasSuffix(file.Path, "/types.go") {
				content = edit(content)
			}
			writeSeed(t, root, file.Path, content)
		}
		output, err := execute(t, "", command...)
		if fits := name == "an extra type"; err != nil || strings.Contains(output, "create  pkgs/models/bills/billstest/new.go\n") != fits || strings.Contains(output, "exists with other fields") == fits {
			t.Errorf("%s: %v\n%s", name, err, output)
		}
	}
}

func TestPagesWithSomeFieldsOnlyGetTestsWithASampleRecord(t *testing.T) {
	root := seedDatabaseProject(t)
	model, err := schema.NewModel("bill", "", []string{"title:string!", "total:int!"})
	if err != nil {
		t.Fatal(err)
	}
	files, err := scaffold.Model{Model: model, Module: "demo"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range scaffold.WithoutTests(files) {
		writeSeed(t, root, file.Path, string(file.Content))
	}
	for _, test := range []struct {
		fields   []string
		isTested bool
	}{{[]string{"title:string!", "total:int!"}, true}, {[]string{"title:string!"}, false}} {
		output, err := execute(t, "", append([]string{"g", "resource", "bill", "--skip-model", "--dry-run"}, test.fields...)...)
		if err != nil || strings.Contains(output, "billstest/new.go") != test.isTested || strings.Contains(output, "get_bill_test.go") != test.isTested || strings.Contains(output, "got no tests") == test.isTested {
			t.Errorf("%v: %v\n%s", test.fields, err, output)
		}
	}
	writeSeed(t, root, "pkgs/models/bills/billstest/new.go", "package billstest\n")
	output, err := execute(t, "", "g", "resource", "bill", "title:string!", "--skip-model", "--dry-run")
	if err != nil || !strings.Contains(output, "create  handlers/bill/get_bill_test.go\n") || strings.Contains(output, "billstest/new.go") {
		t.Errorf("pages of a model with a sample got no tests: %v\n%s", err, output)
	}
}

func TestPagesOfAModelInAnotherFileOnlyGetTestsThatFitIt(t *testing.T) {
	model, err := schema.NewModel("bill", "", []string{"title:string!", "total:int!"})
	if err != nil {
		t.Fatal(err)
	}
	files, err := scaffold.Model{Model: model, Module: "demo"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	root := seedDatabaseProject(t)
	for _, file := range scaffold.WithoutTests(files) {
		writeSeed(t, root, strings.Replace(file.Path, "bills/types.go", "bills/bill.go", 1), string(file.Content))
	}
	for _, test := range []struct {
		fields   []string
		isTested bool
	}{{[]string{"title:string!", "total:int!"}, true}, {[]string{"title:string!"}, false}} {
		output, err := execute(t, "", append([]string{"g", "resource", "bill", "--skip-model", "--dry-run"}, test.fields...)...)
		if err != nil || strings.Contains(output, "get_bill_test.go") != test.isTested || strings.Contains(output, "got no tests") == test.isTested {
			t.Errorf("%v: %v\n%s", test.fields, err, output)
		}
	}
}

func TestSkippingTestsKeepsTheOnesThatExist(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "handlers/order/get_order.go", "package order\n")
	writeSeed(t, root, "handlers/order/get_order_test.go", "package order_test\n")
	writeSeed(t, root, "views/order/json_test.go", "package order_test\n")
	output, err := execute(t, "", "g", "resource", "order", "title", "--force", "--skip-tests", "--dry-run")
	if err != nil || strings.Contains(output, "_test.go") {
		t.Errorf("existing tests are touched: %v\n%s", err, output)
	}
}

func TestComponentsCannotBeDestroyedInProjectsWithModels(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "views/components/layout.templ", "package components\n")
	if _, err := execute(t, "", "d", "handler", "components", "--force"); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("got %v", err)
	}
}

func TestNextStepsFollowTheDatabase(t *testing.T) {
	for want, blueprint := range map[string]scaffold.Project{
		"cd shop|fibril server": {},
		"cd shop|set MONGO_URI in .env to your MongoDB, local or hosted|fibril db:migrate|fibril server": {Database: models.Mongo},
		"cd shop|docker compose up -d --wait|fibril db:migrate|fibril server":                            {Database: models.Mongo, Compose: true},
	} {
		if got := strings.Join(nextSteps("shop", blueprint), "|"); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	t.Chdir(t.TempDir())
	if _, err := execute(t, "", "new", "shop", "--compose", "--dry-run"); err == nil || !strings.Contains(err.Error(), "--db mongo") {
		t.Errorf("--compose without a database: %v", err)
	}
}

func TestDestroyModelNamesTheFilesThatUseIt(t *testing.T) {
	root := seedDatabaseProject(t)
	writeSeed(t, root, "pkgs/models/guests/types.go", "package guests\n")
	writeSeed(t, root, "pkgs/mongo/guests.go", "package mongo\n\nimport \"demo/pkgs/models/guests\"\n")
	writeSeed(t, root, "types/models.go", "package types\n\nimport \"demo/pkgs/models/guests\"\n")
	output, err := execute(t, "", "d", "model", "guest", "--dry-run")
	if err != nil || strings.Contains(output, "stop compiling") {
		t.Errorf("unused: %v\n%s", err, output)
	}
	writeSeed(t, root, "handlers/visit/references.go", "package visit\n\nimport \"demo/pkgs/models/guests\"\n")
	output, err = execute(t, "", "d", "model", "guest", "--dry-run")
	if err != nil || !strings.Contains(output, "stop compiling:\n  handlers/visit/references.go\n") {
		t.Errorf("used: %v\n%s", err, output)
	}
}

func TestResourcesCanReferToThemselves(t *testing.T) {
	seedDatabaseProject(t)
	for field, isMissing := range map[string]bool{"category:ref?": false, "owner:ref?": true} {
		output, err := execute(t, "", "g", "resource", "category", "name:string!", field, "--dry-run")
		if err != nil || strings.Contains(output, "asks for an ID") != isMissing {
			t.Errorf("%s: %v\n%s", field, err, output)
		}
	}
}

func TestNewRefusesUsedFoldersAndDryRunWritesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	output, err := execute(t, "", "new", "demo", "--dry-run", "--fibril-source", ".")
	if err != nil || !strings.Contains(output, "handlers/health/get_health.go") {
		t.Errorf("dry run: %v\n%s", err, output)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Errorf("dry run wrote %v", entries)
	}
	if err := os.WriteFile("notes.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := execute(t, "", "new", ".", "--module", "demo", "--fibril-source", "."); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("used folder: %v", err)
	}
}

func TestDestroyAsksFirst(t *testing.T) {
	root := seedProject(t)
	for _, input := range []string{"", "n\n"} {
		output, err := execute(t, input, "d", "handler", "user")
		if err == nil || !strings.Contains(output, "Warning: 1 of these files") {
			t.Errorf("%q: %v\n%s", input, err, output)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "handlers/user/user.go")); err != nil {
		t.Error(err)
	}
	if output, err := execute(t, "y\n", "d", "handler", "user"); err != nil {
		t.Errorf("%v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(root, "handlers/user")); !os.IsNotExist(err) {
		t.Errorf("still there: %v", err)
	}
}

func TestLintPassesTheExitCodeThrough(t *testing.T) {
	seedProject(t)
	if code := run(t.Context(), []string{"lint"}); code != 2 {
		t.Errorf("got exit code %d, want make's 2", code)
	}
}

func TestServerExplainsMissingFiber(t *testing.T) {
	seedProject(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := execute(t, "", "server"); err == nil || !strings.Contains(err.Error(), "go get -tool github.com/gofiber/cli/fiber@latest") {
		t.Errorf("got %v", err)
	}
}
