package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

func withSupport(found project.Project, files []models.File, skipTests bool) ([]models.File, error) {
	missing, err := missingSupport(found)
	if err != nil {
		return nil, err
	}
	for _, file := range missing {
		if !slices.ContainsFunc(files, func(other models.File) bool { return other.Path == file.Path }) {
			files = append(files, file)
		}
	}
	if skipTests {
		files = slices.DeleteFunc(scaffold.WithoutTests(files), func(file models.File) bool { return path.Dir(file.Path) == "types/typestest" })
	}
	return files, nil
}

func missingSupport(found project.Project) ([]models.File, error) {
	hasApp := isFile(found.Root, "routers", "app.go")
	hasDeps := isFile(found.Root, "types", "typestest", "deps.go")
	if hasApp && hasDeps {
		return nil, nil
	}
	hasComponents := isFolder(found.Root, "views", "components")
	declared, err := os.ReadFile(filepath.Join(found.Root, "types", "types.go"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	files, err := scaffold.Support{
		Name:        filepath.Base(found.Root),
		Module:      found.Module,
		Formats:     found.Config.Formats,
		Mongo:       found.Config.Database == models.Mongo,
		CrossOrigin: isFolder(found.Root, "middlewares", "crossorigin"),
		Components:  hasComponents,
		Pinger:      pingerDependency.Match(declared),
	}.Files()
	if err != nil {
		return nil, err
	}
	hasPages := isFolder(found.Root, "views", "errorpages")
	if hasComponents && !hasApp && !hasPages {
		components, err := missingComponents(found)
		if err != nil {
			return nil, err
		}
		files = append(files, components...)
	}
	return slices.DeleteFunc(files, func(file models.File) bool {
		switch path.Dir(file.Path) {
		case "routers":
			return hasApp
		case "types/typestest":
			return hasDeps
		}
		return hasApp || hasPages
	}), nil
}

func missingComponents(found project.Project) ([]models.File, error) {
	files, err := scaffold.Project{Name: filepath.Base(found.Root)}.ComponentFiles()
	if err != nil || !isFolder(found.Root, "views", "components") {
		return files, err
	}
	existing, err := filepath.Glob(filepath.Join(found.Root, "views", "components", "*.templ"))
	if err != nil {
		return nil, err
	}
	for _, name := range existing {
		content, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(content, []byte("templ Page(")) {
			return nil, nil
		}
	}
	return slices.DeleteFunc(files, func(file models.File) bool { return path.Base(file.Path) != "page.templ" }), nil
}
