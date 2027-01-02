package scaffold

import (
	"errors"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestGeneratedEmailsMatchTheGoldenFiles(t *testing.T) {
	email, err := models.ParseEmail("password_reset")
	if err != nil {
		t.Fatal(err)
	}
	for folder, hasTempl := range map[string]bool{"emails": true, "textemails": false} {
		files, err := Email{Email: email, Module: "demo", HTML: hasTempl}.Files()
		if err != nil {
			t.Fatal(err)
		}
		shared, err := EmailSupport{Name: "demo", HTML: hasTempl}.Files()
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, shared...)
		if want := map[bool]int{true: 5, false: 3}[hasTempl]; len(files) != want {
			t.Errorf("%s: %d files", folder, len(files))
		}
		for index := range files {
			files[index].Path = folder + "/" + files[index].Path
		}
		compare(t, files)
	}
}

func TestGeneratedSignInMatchesTheGoldenFiles(t *testing.T) {
	files, err := Auth{Module: "demo", HTML: true, HTMLEmail: true}.Files()
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{}
	for index, file := range files {
		pages[file.Path] = string(file.Content)
		files[index].Path = "auth/" + file.Path
	}
	compare(t, files)
	withTokens, err := Auth{Module: "demo", HTML: true, JSON: true, HTMLEmail: true}.Files()
	if err != nil {
		t.Fatal(err)
	}
	changed := slices.DeleteFunc(withTokens, func(file models.File) bool { return pages[file.Path] == string(file.Content) })
	for index := range changed {
		changed[index].Path = "authtokens/" + changed[index].Path
	}
	compare(t, changed)
}

func TestGeneratedClerkSignInMatchesTheGoldenFiles(t *testing.T) {
	files, err := ClerkAuth{Module: "demo", HTML: true}.Files()
	if err != nil {
		t.Fatal(err)
	}
	for index := range files {
		files[index].Path = "authclerk/" + files[index].Path
	}
	compare(t, files)
}

func TestSignInWithoutPagesMatchesTheGoldenFiles(t *testing.T) {
	for folder, generate := range map[string]struct{ api, pages func() ([]models.File, error) }{
		"authapi":      {Auth{Module: "demo", JSON: true}.Files, Auth{Module: "demo", HTML: true, JSON: true, HTMLEmail: true}.Files},
		"authclerkapi": {ClerkAuth{Module: "demo"}.Files, ClerkAuth{Module: "demo", HTML: true}.Files},
	} {
		withPages, err := generate.pages()
		if err != nil {
			t.Fatal(err)
		}
		files, err := generate.api()
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			for _, unwanted := range []string{"templ", "HTML", "Cookie:", "SetSessionCookie", "ShowSign", "clerkpage", "/sign-in\")\n", "Redirect"} {
				if !strings.HasSuffix(file.Path, "_test.go") && strings.Contains(string(file.Content), unwanted) || strings.HasSuffix(file.Path, ".templ") {
					t.Errorf("%s has %q", file.Path, unwanted)
				}
			}
		}
		for _, file := range files {
			if !slices.ContainsFunc(withPages, func(page models.File) bool { return page.Path == file.Path }) {
				t.Errorf("%s would stay behind when the project gets pages", file.Path)
			}
		}
		changed := slices.DeleteFunc(files, func(file models.File) bool {
			return slices.ContainsFunc(withPages, func(page models.File) bool {
				return page.Path == file.Path && string(page.Content) == string(file.Content)
			})
		})
		for index := range changed {
			changed[index].Path = folder + "/" + changed[index].Path
		}
		compare(t, changed)
	}
}

func TestGeneratedUsersMatchTheGoldenFiles(t *testing.T) {
	for folder, hasClerkID := range map[string]bool{"password": false, "clerk": true} {
		model, err := schema.NewUserModel(hasClerkID)
		if err != nil {
			t.Fatal(err)
		}
		files, err := Model{Model: model, Module: "demo"}.Files()
		if err != nil {
			t.Fatal(err)
		}
		for index := range files {
			files[index].Path = folder + "/" + files[index].Path
		}
		compare(t, files)
	}
}

func TestGeneratedModelsMatchTheGoldenFiles(t *testing.T) {
	for name, fields := range map[string][]string{
		"note": nil,
		"invoice_item": {
			"title:string!", "body:text?", "quantity:int!", "small:int32", "big:int64", "rate:float", "price:decimal!", "discount:decimal?",
			"active:bool", "issued_at:time!", "due_at:time?", "token:id", "extra:map", "payload:any", "company:ref!", "parent:ref?",
			"tags:[]string", "scores:[]int!", "watchers:[]ref",
			"address:{street:string!,zip:string?,geo:{lat:float,lng:float}}", "billing:{name:string!}?",
			"lines:[]{product:ref,qty:int!}!", "comments:[]{author:ref,at:time}",
		},
	} {
		model, err := schema.NewModel(name, "", fields)
		if err != nil {
			t.Fatal(err)
		}
		files, err := Model{Model: model, Module: "demo"}.Files()
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 5 {
			t.Errorf("%s: %d files", name, len(files))
		}
		compare(t, files)
	}
}

func TestGeneratedMigrationMatchesTheGoldenFile(t *testing.T) {
	files, err := Migration{Migration: models.Migration{Version: 20260102150405, Name: "add_currency"}}.Files()
	if err != nil {
		t.Fatal(err)
	}
	compare(t, files)
}

func TestMigrationsThatSwitchSignInMatchTheGoldenFiles(t *testing.T) {
	for version, isToClerk := range map[int64]bool{20260102150406: true, 20260102150407: false} {
		name := map[bool]string{true: "switch_to_clerk", false: "switch_to_password"}[isToClerk]
		files, err := AuthSwitch{Migration: models.Migration{Version: version, Name: name}, Collection: "users", ToClerk: isToClerk}.Files()
		if err != nil {
			t.Fatal(err)
		}
		compare(t, files)
	}
}

func crudFor(t *testing.T, formats ...models.Format) []models.File {
	t.Helper()
	model, err := schema.NewModel("order_line", "", []string{
		"title:string!", "body:text?", "quantity:int!", "price:decimal", "active:bool", "approved:bool?", "due_at:time?", "extra:map",
		"company:ref!", "partner:ref?", "tags:[]string", "watchers:[]ref", "flags:[]bool",
		"billing:{name:string!}?", "address:{street:string?}!", "parts:[]{company:ref,sizes:[]{name:string!}}!",
	})
	if err != nil {
		t.Fatal(err)
	}
	crud, err := NewCrud("demo", model, formats, []Reference{
		{Type: "Company", Package: "companies", Plural: "Companies", Label: "Name", LabelKey: "name", Paths: []string{"companyId", "parts.companyId"}},
		{Type: "Watcher", Package: "watchers", Plural: "Watchers", Label: "ID.String()", LabelKey: "id", Paths: []string{"watcherIds"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	files, err := crud.Files()
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestGeneratedResourcesMatchTheGoldenFiles(t *testing.T) {
	files := crudFor(t, models.HTML, models.JSON)
	if len(files) != 26 {
		t.Errorf("%d files", len(files))
	}
	compare(t, files)
}

func crudWithFiles(t *testing.T, name string, formats ...models.Format) Crud {
	t.Helper()
	model, err := schema.NewModel(name, "", []string{"title:string!", "cover:image?", "audio:audio!", "clips:[]video", "tracks:[]{name:string!,notes:file}"})
	if err != nil {
		t.Fatal(err)
	}
	crud, err := NewCrud("demo", model, formats, nil)
	if err != nil {
		t.Fatal(err)
	}
	return crud
}

func TestResourcesWithFilesMatchTheGoldenFiles(t *testing.T) {
	crud := crudWithFiles(t, "episode", models.HTML, models.JSON)
	crud.RequiresUser = true
	files, err := crud.Files()
	if err != nil {
		t.Fatal(err)
	}
	described, err := Model{Model: crud.Model, Module: "demo"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	components, err := FileComponents{}.Files()
	if err != nil {
		t.Fatal(err)
	}
	files = append(append(files, described...), components...)
	files = slices.DeleteFunc(files, func(file models.File) bool {
		return !strings.Contains(string(file.Content), "ile") && path.Base(file.Path) != "routes.go" && path.Base(file.Path) != "uploads.go" || strings.HasPrefix(file.Path, "pkgs/mongo/")
	})
	if len(files) != 19 {
		t.Errorf("%d files", len(files))
	}
	for index := range files {
		files[index].Path = "withfiles/" + files[index].Path
	}
	compare(t, files)
}

func TestAModelCalledFileCanHaveFiles(t *testing.T) {
	crud := crudWithFiles(t, "file", models.HTML, models.JSON)
	files, err := crud.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		imported := importsOf(t, file)
		slices.Sort(imported)
		if len(slices.Compact(slices.Clone(imported))) != len(imported) {
			t.Errorf("%s: %v", file.Path, imported)
		}
		if strings.Contains(string(file.Content), " files.New[") {
			t.Errorf("%s uses the package of the model:\n%s", file.Path, file.Content)
		}
	}
	checkImports(t, crud.Files)
}

func TestFormsWithFilesHaveOneUploadScriptOutsideTheirRows(t *testing.T) {
	for spec, want := range map[string]int{"cover:image": 1, "clips:[]video": 1, "tracks:[]{audio:audio}": 1, "title:string": 0} {
		model, err := schema.NewModel("album", "", []string{"name:string!", spec})
		if err != nil {
			t.Fatal(err)
		}
		crud, err := NewCrud("demo", model, []models.Format{models.HTML}, nil)
		if err != nil {
			t.Fatal(err)
		}
		files, err := crud.Files()
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if path.Base(file.Path) != "html.templ" {
				continue
			}
			_, form, _ := strings.Cut(string(file.Content), "\ntempl formPage(")
			form, _, _ = strings.Cut(form, "\n}\n")
			if strings.Count(form, "@components.FileUploads()") != want || strings.Count(string(file.Content), "@components.FileUploads()") != want {
				t.Errorf("%s:\n%s", spec, file.Content)
			}
		}
	}
}

func TestPagesThatHideTheFilesOfAModelImportOnlyWhatTheyUse(t *testing.T) {
	model, err := schema.NewModel("episode", "", []string{"title:string!"})
	if err != nil {
		t.Fatal(err)
	}
	kept := model.WithRulesOf([]byte("package episodes\n\nimport \"github.com/waasi/fibril/pkgs/data\"\n\ntype Episode struct {\n\tCover data.File\n}\n"))
	for _, formats := range [][]models.Format{{models.HTML}, {models.JSON}, {models.HTML, models.JSON}} {
		crud, err := NewCrud("demo", kept, formats, nil)
		if err != nil {
			t.Fatal(err)
		}
		crud.IsPartial = true
		checkImports(t, crud.Files)
		files, err := crud.Files()
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file.Path, ".templ") && strings.Contains(string(file.Content), "storage/files") {
				t.Errorf("%s imports the files it doesn't show:\n%s", file.Path, file.Content)
			}
		}
	}
}

func TestResourcesForSignedInPeopleMatchTheGoldenFiles(t *testing.T) {
	model, err := schema.NewModel("order_line", "", []string{"title:string!"})
	if err != nil {
		t.Fatal(err)
	}
	crud, err := NewCrud("demo", model, []models.Format{models.HTML, models.JSON}, nil)
	if err != nil {
		t.Fatal(err)
	}
	crud.RequiresUser = true
	files, err := crud.Files()
	if err != nil {
		t.Fatal(err)
	}
	files = slices.DeleteFunc(files, func(file models.File) bool {
		isHandlerTest := strings.HasPrefix(file.Path, "handlers/") && strings.HasSuffix(file.Path, "_test.go")
		return !isHandlerTest && path.Base(file.Path) != "routes.go"
	})
	if len(files) != 8 {
		t.Errorf("%d files", len(files))
	}
	for index := range files {
		files[index].Path = "signedin/" + files[index].Path
	}
	compare(t, files)
}

func TestResourcesWithoutHTMLHaveNoPages(t *testing.T) {
	for _, file := range crudFor(t, models.JSON) {
		content := string(file.Content)
		for _, unwanted := range []string{"templ", "Redirect", "new_", "edit_", "Names", "Options", "/new\"", "Notice", "CheckAccept", "renderMissing"} {
			if strings.Contains(content, unwanted) || strings.Contains(file.Path, unwanted) {
				t.Errorf("%s mentions %s", file.Path, unwanted)
			}
		}
	}
}

func TestGeneratedVariablesNeverHideAModelPackage(t *testing.T) {
	hidden := map[string]bool{}
	for _, file := range crudFor(t, models.HTML, models.JSON) {
		if !strings.HasSuffix(file.Path, ".go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Path, file.Content, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declared := range parsed.Decls {
			function, ok := declared.(*ast.FuncDecl)
			if !ok || !strings.Contains(source(file, function.Body), "orderlines.") {
				continue
			}
			for _, name := range declaredIn(function) {
				hidden[name] = true
			}
		}
	}
	for name := range hidden {
		model, err := schema.NewModel(name, "", nil)
		if err == nil && model.Package == name {
			t.Errorf("a model in package %s is hidden by a variable: rename the variable or reserve the name", name)
		}
	}
	if !hidden["deps"] {
		t.Errorf("found no variables: %v", hidden)
	}
}

func TestGeneratedImportsNeverClashWithAModelPackage(t *testing.T) {
	names := []string{"routers", "slices"}
	for _, file := range crudFor(t, models.HTML, models.JSON) {
		names = append(names, importsOf(t, file)...)
	}
	for _, name := range names {
		model, err := schema.NewModel(name, "", nil)
		if err != nil || model.Package != name {
			continue
		}
		crud, err := NewCrud("demo", model, []models.Format{models.HTML, models.JSON}, nil)
		if err != nil {
			continue
		}
		files, err := crud.Files()
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			imported := importsOf(t, file)
			slices.Sort(imported)
			if len(slices.Compact(slices.Clone(imported))) != len(imported) {
				t.Errorf("a model in package %s clashes with an import of %s: %v", name, file.Path, imported)
			}
		}
	}
}

func TestGeneratedFilesUseEveryImport(t *testing.T) {
	order, err := models.ParseResource("order")
	if err != nil {
		t.Fatal(err)
	}
	var actions []Action
	for _, name := range []string{"list", "show", "archive"} {
		action, err := models.ParseAction(order, name)
		if err != nil {
			t.Fatal(err)
		}
		actions = append(actions, Action{Action: action, Resource: order, Route: action.Route()})
	}
	fieldSets := [][]string{
		nil, {"title:string!"}, {"note:text?"}, {"total:int!"}, {"price:decimal"}, {"due_at:time?"}, {"paid:bool!"}, {"token:id!"}, {"extra:map!"}, {"raw:any"}, {"tags:[]string!"},
		{"owner:ref!"}, {"owners:[]ref"}, {"address:{street:string!}?"}, {"rows:[]{at:time!,price:decimal!}!"}, {"title:string!", "owner:ref!", "price:decimal!", "at:time!"},
		{"cover:image!"}, {"cover:image?"}, {"clips:[]video"}, {"rows:[]{scan:file!}", "owner:ref"},
	}
	for _, formats := range [][]models.Format{nil, {models.HTML}, {models.JSON}, {models.XML}, {models.HTML, models.JSON}, {models.HTML, models.XML}, {models.JSON, models.XML}, {models.HTML, models.JSON, models.XML}} {
		resource := Resource{Module: "demo", Resource: order, Formats: formats, Actions: actions}
		checkImports(t, resource.SharedFiles)
		checkImports(t, resource.ActionFiles)
		resource.RequiresUser = true
		resource.Actions = slices.Clone(actions)
		for index := range resource.Actions {
			resource.Actions[index].IsSignedIn, resource.Actions[index].Access = true, UserAccess
		}
		checkImports(t, resource.SharedFiles)
		checkImports(t, resource.ActionFiles)
		if formats == nil {
			continue
		}
		for _, database := range []models.Database{models.NoDatabase, models.Mongo} {
			checkImports(t, Project{Name: "demo", Module: "demo", Formats: formats, FibrilVersion: "v0.1.0", Database: database}.Files)
		}
		for _, hasPinger := range []bool{true, false} {
			checkImports(t, Support{Name: "demo", Module: "demo", Formats: formats, Pinger: hasPinger, Mongo: !hasPinger}.Files)
		}
		for _, fields := range fieldSets {
			model, err := schema.NewModel("order", "", fields)
			if err != nil {
				t.Fatal(err)
			}
			checkImports(t, Model{Model: model, Module: "demo"}.Files)
			if formats[0] == models.XML {
				continue
			}
			for _, references := range [][]Reference{nil, {{Type: "Owner", Package: "owners", Plural: "Owners", Label: "Name", LabelKey: "name", Paths: []string{"ownerId"}}}} {
				crud, err := NewCrud("demo", model, formats, references)
				if err != nil {
					t.Fatal(err)
				}
				checkImports(t, crud.Files)
				crud.IsPartial = true
				checkImports(t, crud.Files)
				crud.RequiresUser = true
				checkImports(t, crud.Files)
			}
		}
	}
}

func checkImports(t *testing.T, render func() ([]models.File, error)) {
	t.Helper()
	files, err := render()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Path, ".go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Path, file.Content, 0)
		if err != nil {
			t.Fatal(err)
		}
		used := map[string]bool{"v3": true, "_": true}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				if name, ok := selector.X.(*ast.Ident); ok {
					used[name.Name] = true
				}
			}
			return true
		})
		for _, name := range importsOf(t, file) {
			if !used[name] {
				t.Errorf("%s imports %s and doesn't use it:\n%s", file.Path, name, file.Content)
			}
		}
	}
}

func importsOf(t *testing.T, file models.File) []string {
	t.Helper()
	if !strings.HasSuffix(file.Path, ".go") {
		return nil
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file.Path, file.Content, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(parsed.Imports))
	for _, spec := range parsed.Imports {
		if spec.Name != nil {
			names = append(names, spec.Name.Name)
			continue
		}
		names = append(names, path.Base(strings.Trim(spec.Path.Value, `"`)))
	}
	return names
}

func source(file models.File, node ast.Node) string {
	return string(file.Content[node.Pos()-1 : node.End()-1])
}

func declaredIn(function *ast.FuncDecl) []string {
	var names []string
	ast.Inspect(function, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Field:
			for _, name := range node.Names {
				names = append(names, name.Name)
			}
		case *ast.AssignStmt:
			for _, target := range node.Lhs {
				if name, ok := target.(*ast.Ident); ok && node.Tok == token.DEFINE {
					names = append(names, name.Name)
				}
			}
		}
		return true
	})
	return names
}

func TestReservedResourcesAreRejected(t *testing.T) {
	for _, name := range []string{"main", "fiber", "test"} {
		model, err := schema.NewModel(name, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := NewCrud("demo", model, []models.Format{models.JSON}, nil); !errors.Is(err, models.ErrInvalidName) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func compare(t *testing.T, files []models.File) {
	t.Helper()
	for _, file := range files {
		golden := filepath.Join("testdata", "golden", filepath.FromSlash(file.Path)+".golden")
		if *update {
			if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(golden, file.Content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != string(file.Content) {
			t.Errorf("%s changed: check it, then run go test ./pkgs/generator/scaffold -update\n%s", file.Path, file.Content)
		}
	}
}

func TestTheServerFileOfOlderProjectsIsStillKnown(t *testing.T) {
	for name, auth := range map[string]Auth{
		"auth":       {HTML: true, HTMLEmail: true},
		"authtokens": {HTML: true, JSON: true, HTMLEmail: true},
		"authapi":    {JSON: true},
	} {
		auth.Module, auth.OnlyArgon2id = "demo", true
		files, err := auth.Files()
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata", "v0.5.0", name+".golden"))
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(files, func(file models.File) bool { return file.Path == "cmd/server/authentication.go" })
		if index < 0 || string(files[index].Content) != string(want) {
			t.Errorf("%s: v0.5.0 wrote another file", name)
		}
	}
}
