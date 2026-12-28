package scaffold

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
)

var update = flag.Bool("update", false, "rewrite the golden files")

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
		if len(files) != 2 {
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

func crudFor(t *testing.T, formats ...models.Format) []models.File {
	t.Helper()
	model, err := schema.NewModel("order_line", "", []string{
		"title:string!", "body:text?", "quantity:int!", "price:decimal", "active:bool", "approved:bool?", "due_at:time?", "extra:map",
		"company:ref!", "partner:ref?", "tags:[]string", "watchers:[]ref", "flags:[]bool",
		"billing:{name:string!}?", "parts:[]{company:ref,sizes:[]{name:string!}}!",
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
	if len(files) != 17 {
		t.Errorf("%d files", len(files))
	}
	compare(t, files)
}

func TestResourcesWithoutHTMLHaveNoPages(t *testing.T) {
	for _, file := range crudFor(t, models.JSON) {
		content := string(file.Content)
		for _, unwanted := range []string{"templ", "Redirect", "new_", "edit_", "Names", "Options", "/new\"", "Notice"} {
			if strings.Contains(content, unwanted) || strings.Contains(file.Path, unwanted) {
				t.Errorf("%s mentions %s", file.Path, unwanted)
			}
		}
	}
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
