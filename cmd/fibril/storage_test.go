package main

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/models"
)

var spaces = regexp.MustCompile(` +`)

var storageFiles = []string{"types/types.go", "types/typestest/deps.go", "cmd/server/main.go", "cmd/server/storage.go", "routers/app.go", ".gitignore"}

func readAll(t *testing.T, root string, names []string) string {
	t.Helper()
	var content strings.Builder
	for _, name := range names {
		content.WriteString(readSeed(t, root, name))
	}
	return content.String()
}

func TestStorageIsConnectedOnce(t *testing.T) {
	for _, database := range []models.Database{models.Mongo, models.NoDatabase} {
		t.Run(string(database), func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, database)
			output, err := execute(t, "", "g", "storage")
			if err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			for file, want := range map[string]string{
				"types/types.go":          "Storage storage.Storage",
				"types/typestest/deps.go": "Storage: memory.New()",
				"cmd/server/main.go":      "Storage: newStorage()",
				"cmd/server/storage.go":   "func newStorage()",
				"routers/app.go":          "\tapp.Use(conventions.ServeFiles(storage.NewLinks(deps.Storage)))\n",
				".gitignore":              "\n/storage/\n",
			} {
				if content := spaces.ReplaceAllString(readSeed(t, root, file), " "); strings.Count(content, want) != 1 {
					t.Errorf("%s should have %q once:\n%s", file, want, content)
				}
			}
			names := storageFiles
			if database == models.Mongo {
				names = append([]string{localSettings, exampleSettings}, names...)
				for _, name := range names[:2] {
					if !strings.HasSuffix(readSeed(t, root, name), "\nSTORAGE=disk\n") {
						t.Errorf("%s:\n%s", name, readSeed(t, root, name))
					}
				}
			}
			if isTold := strings.Contains(output, "Set it in the environment:\n  STORAGE=disk"); isTold == (database == models.Mongo) {
				t.Errorf("the setting is explained: %v\n%s", isTold, output)
			}
			before := readAll(t, root, names)
			if output, err := execute(t, "", "g", "storage", "--adapter", "disk"); err != nil || readAll(t, root, names) != before {
				t.Errorf("a second time changed files: %v\n%s", err, output)
			}
		})
	}
}

func TestStorageExplainsWhatItCannotDo(t *testing.T) {
	for name, test := range map[string]struct {
		files map[string]string
		args  []string
		want  string
	}{
		"unknown adapter":     {nil, []string{"--adapter", "ftp"}, `unknown adapter "ftp"`},
		"own storage":         {map[string]string{"types/types.go": "package types\n\ntype Deps struct {\n\tStorage string\n}\n"}, nil, "\n  Storage storage.Storage"},
		"a taken import":      {map[string]string{"types/types.go": "package types\n\nimport \"demo/pkgs/storage\"\n\ntype Deps struct {\n\tFiles storage.Files\n}\n"}, nil, "Storage fibrilstorage.Storage"},
		"other file in place": {map[string]string{"cmd/server/storage.go": "package main\n"}, nil, "doesn't declare newStorage"},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
			for file, content := range test.files {
				writeSeed(t, root, file, content)
			}
			names := []string{"types/types.go", "cmd/server/main.go", "routers/app.go", localSettings}
			before := readAll(t, root, names)
			if output, err := execute(t, "", append([]string{"g", "storage"}, test.args...)...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v\n%s", err, output)
			}
			if readAll(t, root, names) != before {
				t.Error("something was written")
			}
		})
	}
}

func TestUnusualStorageWiringIsExplained(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { serve(buildDeps()) }\n")
	writeSeed(t, root, "routers/app.go", "package routers\n\nfunc NewApp(deps types.Deps) *fiber.App { return build(deps) }\n")
	writeSeed(t, root, "types/typestest/deps.go", "package typestest\n\nfunc NewDeps() types.Deps { var deps types.Deps; return deps }\n")
	output, err := execute(t, "", "g", "storage")
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	for _, want := range []string{"Storage: newStorage(),", "app.Use(" + servedFiles + ")", "Storage: memory.New(),", memoryImport} {
		if !strings.Contains(output, want) {
			t.Errorf("%q is not explained:\n%s", want, output)
		}
	}
}

func TestAStorageOfYourOwnIsKept(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "types/types.go", "package types\n\nimport \"github.com/waasi/fibril/pkgs/storage\"\n\ntype Deps struct {\n\tStorage storage.Storage\n}\n")
	writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { serve(types.Deps{Storage: dropbox.New()}) }\n")
	before := readAll(t, root, []string{"cmd/server/main.go", localSettings, exampleSettings})
	if output, err := execute(t, "", "g", "storage"); err != nil || strings.Contains(output, "STORAGE") {
		t.Fatalf("%v\n%s", err, output)
	}
	if readAll(t, root, []string{"cmd/server/main.go", localSettings, exampleSettings}) != before || isFile(root, storageFile) {
		t.Error("the server changed")
	}
	if !strings.Contains(readSeed(t, root, "routers/app.go"), servedFiles) {
		t.Error("public files are not served")
	}
}

func TestAdaptersAreAddedNextToTheOthers(t *testing.T) {
	for name, adapter := range storageAdapters {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
			output, err := execute(t, "", "g", "storage", "--adapter", name, "--dry-run")
			if err != nil || !strings.Contains(output, "STORAGE="+name) || !strings.Contains(output, storageGuide) || isFile(root, storageFile) {
				t.Fatalf("%v\n%s", err, output)
			}
			for range 2 {
				found, err := project.Find(".")
				if err != nil {
					t.Fatal(err)
				}
				plan, err := planStorage(found, false)
				if err != nil {
					t.Fatal(err)
				}
				if err := plan.addAdapter(found, name, adapter); err != nil {
					t.Fatal(err)
				}
				applyPlan(t, root, mailerPlan{filePlan: plan.filePlan})
			}
			server := readSeed(t, root, storageFile)
			for _, want := range []string{`case "disk":`, `case "` + name + `":`, adapter.body, `"` + adapter.source + `"`} {
				if strings.Count(server, want) != 1 {
					t.Errorf("%q should be there once:\n%s", want, server)
				}
			}
			example := readSeed(t, root, exampleSettings)
			for _, setting := range append([]string{diskSetting}, adapter.settings...) {
				if strings.Count(example, "\n"+setting+"\n") != 1 {
					t.Errorf("%q should be there once:\n%s", setting, example)
				}
			}
			if local := readSeed(t, root, localSettings); !strings.Contains(local, "\n"+diskSetting+"\n") || strings.Contains(local, "STORAGE_BUCKET") {
				t.Errorf("development should stay on disk:\n%s", local)
			}
		})
	}
}

func TestAnAdapterForAStorageOfYourOwnIsExplained(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "types/types.go", "package types\n\nimport \"github.com/waasi/fibril/pkgs/storage\"\n\ntype Deps struct {\n\tStorage storage.Storage\n}\n")
	writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { serve(types.Deps{Storage: dropbox.New()}) }\n")
	output, err := execute(t, "", "g", "storage", "--adapter", "s3", "--dry-run")
	if err != nil || !strings.Contains(output, "s3.New(context.Background())") || isFile(root, storageFile) {
		t.Errorf("%v\n%s", err, output)
	}
}

func TestStorageCanSkipTestsAndLaterTestsHaveIt(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
	before := readSeed(t, root, "types/typestest/deps.go")
	if output, err := execute(t, "", "g", "storage", "--skip-tests"); err != nil || readSeed(t, root, "types/typestest/deps.go") != before {
		t.Fatalf("%v\n%s", err, output)
	}
	if output, err := execute(t, "", "g", "storage"); err != nil || !strings.Contains(readSeed(t, root, "types/typestest/deps.go"), "memory.New()") {
		t.Errorf("%v\n%s", err, output)
	}
}

func TestProjectsWithoutTheStoragePackageAreRefused(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "go.mod", "module demo\n\ngo 1.27.5\n\nrequire github.com/waasi/fibril v0.7.0\n")
	before := readSeed(t, root, "types/types.go")
	err := generateStorage(newRootCommand(), storageRequest{adapter: diskAdapter, version: "v0.8.0"}, engine.Options{})
	if !errors.Is(err, project.ErrOldFibril) || readSeed(t, root, "types/types.go") != before || isFile(root, storageFile) {
		t.Errorf("got %v", err)
	}
}

func TestCleaningNeedsAServerThatCleans(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	if _, err := execute(t, "", "storage:clean"); err == nil || !strings.Contains(err.Error(), "run fibril g storage first") {
		t.Errorf("without a storage: %v", err)
	}
	if output, err := execute(t, "", "g", "storage"); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if output, err := execute(t, "", "storage:clean", "--dry-run"); err != nil || !strings.Contains(output, "STORAGE_CLEAN_AFTER") {
		t.Errorf("--dry-run: %v\n%s", err, output)
	}
	writeSeed(t, root, storageFile, "package main\n\nfunc newStorage() storage.Storage { return nil }\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	command := newRootCommand()
	command.SetArgs([]string{"storage:clean"})
	if err := command.ExecuteContext(ctx); err == nil || !strings.Contains(err.Error(), "would start the server") {
		t.Errorf("a server that doesn't clean: %v", err)
	}
}

func TestCleaningNeedsAStorageThatIsUsed(t *testing.T) {
	const ownStorage = "package main\n\nfunc main() { serve(types.Deps{Storage: dropbox.New()}) }\n"
	for name, test := range map[string]struct {
		files     map[string]string
		isCleaned bool
	}{
		"as generated":  {nil, true},
		"not connected": {map[string]string{"cmd/server/main.go": "package main\n\nfunc main() { serve(buildDeps()) }\n"}, false},
		"replaced":      {map[string]string{"cmd/server/main.go": ownStorage}, false},
		"replaced, and cleaned": {map[string]string{
			"cmd/server/main.go": "package main\n\nfunc main() { store := dropbox.New(); storage.CleanUp(ctx, store, os.Args[1:]); serve(types.Deps{Storage: store}) }\n",
		}, true},
		"in a variable":      {map[string]string{"cmd/server/main.go": "package main\n\nfunc main() { store := newStorage(); serve(types.Deps{Storage: store}) }\n"}, true},
		"wrapped":            {map[string]string{"cmd/server/main.go": "package main\n\nfunc main() { serve(types.Deps{Storage: logged(newStorage())}) }\n"}, true},
		"named in a comment": {map[string]string{"cmd/server/main.go": "package main\n\nfunc main() {\n\t// Storage: newStorage(),\n\tserve(types.Deps{Storage: dropbox.New()})\n}\n"}, false},
		"replaced, with a doc comment": {map[string]string{
			"cmd/server/main.go":    ownStorage,
			"cmd/server/storage.go": "package main\n\n// newStorage opens the storage\nfunc newStorage() storage.Storage { storage.CleanUp(ctx, nil, nil); return nil }\n",
		}, false},
		"cleaned in a comment": {map[string]string{"cmd/server/main.go": "package main\n\n// storage.CleanUp(ctx, store, os.Args[1:])\nfunc main() { serve(types.Deps{Storage: dropbox.New()}) }\n"}, false},
		"assigned":             {map[string]string{"cmd/server/main.go": "package main\n\nfunc main() { var deps types.Deps; deps.Storage = newStorage(); serve(deps) }\n"}, true},
	} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		if output, err := execute(t, "", "g", "storage"); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		for file, content := range test.files {
			writeSeed(t, root, file, content)
		}
		output, err := execute(t, "", "storage:clean", "--dry-run")
		if (err == nil) != test.isCleaned || err != nil && !strings.Contains(err.Error(), "would start the server") {
			t.Errorf("%s: %v\n%s", name, err, output)
		}
	}
}
