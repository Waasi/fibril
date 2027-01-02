package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/models"
)

func TestResourcesWithFilesBringTheirStorage(t *testing.T) {
	seedWholeProject(t, []models.Format{models.HTML, models.JSON}, models.Mongo)
	output, err := execute(t, "", "g", "resource", "episode", "title:string!", "cover:image?", "clips:[]video", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	for _, want := range []string{
		"create  handlers/episode/create_episode_upload.go", "create  handlers/episode/create_episode_upload_test.go",
		"create  views/components/files.go", "create  views/components/files.templ", "create  cmd/server/storage.go",
		"update  types/types.go", "update  types/typestest/deps.go", "update  routers/app.go", "update  cmd/server/main.go", "update  .env",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("no %q in\n%s", want, output)
		}
	}
	if output, err := execute(t, "", "g", "resource", "note", "title:string!", "--dry-run"); err != nil || strings.Contains(output, "storage") || strings.Contains(output, "files") {
		t.Errorf("a resource without files: %v\n%s", err, output)
	}
}

func TestFileComponentsAreWrittenOnce(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML, models.JSON}, models.Mongo)
	writeSeed(t, root, "views/components/uploads.templ", "package components\n\ntempl FileField() {\n}\n")
	output, err := execute(t, "", "g", "resource", "episode", "cover:image", "--dry-run")
	if err != nil || strings.Contains(output, "views/components/files") {
		t.Errorf("components that exist: %v\n%s", err, output)
	}
	if err := os.Remove(filepath.Join(root, "views/components/uploads.templ")); err != nil {
		t.Fatal(err)
	}
	writeSeed(t, root, "views/components/files.go", "package components\n")
	if output, err := execute(t, "", "g", "resource", "episode", "cover:image", "--force"); err == nil || !strings.Contains(err.Error(), "views/components/files.go exists") {
		t.Errorf("another file with that name: %v\n%s", err, output)
	}
}

func TestFilesNeedAFibrilThatKnowsThem(t *testing.T) {
	fields := []string{"cover:image"}
	for name, generate := range map[string]func() error{
		"resource": func() error {
			return generateResource(newRootCommand(), "episode", fields, resourceOptions{Options: &engine.Options{}, version: "v0.8.0"})
		},
		"model": func() error {
			return generateModel(newRootCommand(), "episode", fields, modelOptions{Options: &engine.Options{}, version: "v0.8.0"})
		},
	} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		writeSeed(t, root, "go.mod", "module demo\n\ngo 1.27.5\n\nrequire github.com/waasi/fibril v0.7.0\n")
		if err := generate(); err == nil || !strings.Contains(err.Error(), "v0.8.0") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestModelsWithFilesSayWhatElseTheyNeed(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	output, err := execute(t, "", "g", "model", "episode", "cover:image?")
	if err != nil || !strings.Contains(output, "fibril g storage") || !strings.Contains(output, "files.New[episodes.Episode](deps.Storage)") {
		t.Errorf("%v\n%s", err, output)
	}
	if source := readSeed(t, root, "pkgs/models/episodes/types.go"); !strings.Contains(source, `file:"image"`) {
		t.Errorf("got\n%s", source)
	}
	if output, err := execute(t, "", "g", "model", "note", "title"); err != nil || strings.Contains(output, "storage") {
		t.Errorf("a model without files: %v\n%s", err, output)
	}
}

func TestPagesOfAKeptModelLookAfterTheFilesTheyDoNotShow(t *testing.T) {
	for name, formats := range map[string][]models.Format{"pages": {models.HTML, models.JSON}, "json": {models.JSON}, "html": {models.HTML}} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, formats, models.Mongo)
			if output, err := execute(t, "", "g", "model", "episode", "title:string!", "cover:image?"); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			if output, err := execute(t, "", "g", "resource", "episode", "title:string!", "--skip-model"); err != nil && !strings.Contains(err.Error(), "not compiled") {
				t.Fatalf("%v\n%s", err, output)
			}
			for file, want := range map[string]string{
				"create_episode.go": "recordFiles.Create(", "update_episode.go": "recordFiles.Update(", "delete_episode.go": "recordFiles.Delete(",
				"delete_episode_test.go": "DeletesItsFiles(", "create_episode_upload.go": "recordFiles.Link(",
			} {
				if source := readSeed(t, root, "handlers/episode/"+file); !strings.Contains(source, want) {
					t.Errorf("%s has no %s:\n%s", file, want, source)
				}
			}
			if source := readSeed(t, root, "types/types.go"); !strings.Contains(source, "storage.Storage") {
				t.Errorf("the project has no storage:\n%s", source)
			}
			if _, err := os.Stat(filepath.Join(root, "views/components/files.go")); err == nil {
				t.Error("the components for files were written, but no page shows one")
			}
		})
	}
}
