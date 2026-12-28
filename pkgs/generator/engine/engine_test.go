package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/waasi/fibril/pkgs/models"
)

func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestRenderFillsPathsAndFormatsGo(t *testing.T) {
	templates := fstest.MapFS{
		"[%.Package%]/file.go.tmpl": {Data: []byte("package [%.Package%]\nvar   a=1\n")},
		"hook.tmpl":                 {Data: []byte("#!/bin/sh\necho {{raw}}\n")},
	}
	files, err := Render(templates, map[string]string{"Package": "user"})
	if err != nil {
		t.Fatal(err)
	}
	want := []models.File{
		{Path: "user/file.go", Content: []byte("package user\n\nvar a = 1\n")},
		{Path: "hook", Content: []byte("#!/bin/sh\necho {{raw}}\n"), Executable: true},
	}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("got %+v", files)
	}
}

func TestRenderRejectsMissingValuesAndInvalidGo(t *testing.T) {
	for name, source := range map[string]string{"missing": "package [%.Nope%]", "invalid": "package"} {
		templates := fstest.MapFS{"file.go.tmpl": {Data: []byte(source)}}
		if _, err := Render(templates, map[string]string{}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestWriteSkipsForcesAndUpdates(t *testing.T) {
	seed := func(t *testing.T) string {
		root := t.TempDir()
		for _, name := range []string{"kept", "edited"} {
			if err := os.WriteFile(filepath.Join(root, name), []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}
	files := []models.File{
		{Path: "kept", Content: []byte("new")},
		{Path: "edited", Content: []byte("new"), Update: true},
		{Path: "deep/fresh", Content: []byte("new"), Executable: true},
	}
	tests := []struct {
		name    string
		options Options
		want    models.Report
		kept    string
		written bool
	}{
		{"skip", Options{}, models.Report{Created: []string{"deep/fresh"}, Updated: []string{"edited"}, Skipped: []string{"kept"}}, "old", true},
		{"force", Options{Force: true}, models.Report{Created: []string{"deep/fresh"}, Updated: []string{"edited"}, Overwritten: []string{"kept"}}, "new", true},
		{"dry run", Options{Force: true, DryRun: true}, models.Report{Created: []string{"deep/fresh"}, Updated: []string{"edited"}, Overwritten: []string{"kept"}}, "old", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := seed(t)
			report, err := Write(root, files, test.options)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(report, test.want) {
				t.Errorf("got %+v", report)
			}
			if got := read(t, filepath.Join(root, "kept")); got != test.kept {
				t.Errorf("kept is %q", got)
			}
			info, err := os.Stat(filepath.Join(root, "deep/fresh"))
			if (err == nil) != test.written {
				t.Errorf("fresh written: %v", err)
			}
			if err == nil && info.Mode().Perm()&0o100 == 0 {
				t.Error("fresh is not executable")
			}
		})
	}
}
