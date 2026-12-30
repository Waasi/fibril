package main

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

type filePlan struct {
	files  []models.File
	manual []string
}

func providedValue(root string, dependency wiring.Dependency) (string, error) {
	isDeclared, err := declares(root, dependency, nil)
	if err != nil || !isDeclared {
		return "", err
	}
	sources, err := readPackage(root, "cmd/server")
	if err != nil {
		return "", err
	}
	return wiring.Provided(sources, dependency.Name)
}

func (plan *filePlan) addToTests(found project.Project, name, value, source string) error {
	known, err := declaredIn(found.Root, "types/typestest")
	if err != nil {
		return err
	}
	if slices.Contains(known, "NewDeps") {
		provide := func(content []byte) ([]byte, error) {
			return wiring.Provide(content, name, value, source)
		}
		return plan.editOrExplain(found.Root, "types/typestest", provide, "In types/typestest, import "+source+" and set this in types.Deps{...}:\n  "+name+": "+value+",")
	}
	missing, err := missingSupport(found, plan.files)
	if err != nil {
		return err
	}
	for _, file := range missing {
		if path.Dir(file.Path) == "types/typestest" {
			plan.files = append(plan.files, file)
		}
	}
	return nil
}

func (plan *filePlan) addLines(root, name string, settings []string) error {
	current, err := readProjectFile(root, name)
	if err != nil || current == nil {
		return err
	}
	for _, planned := range plan.files {
		if planned.Path == name {
			current = planned.Content
		}
	}
	updated := string(current)
	for _, setting := range settings {
		name, _, _ := strings.Cut(setting, "=")
		if strings.Contains("\n"+updated, "\n"+name+"=") {
			continue
		}
		if updated != "" && !strings.HasSuffix(updated, "\n") {
			updated += "\n"
		}
		updated += setting + "\n"
	}
	if updated != string(current) {
		plan.replace(models.File{Path: name, Content: []byte(updated), Update: true})
	}
	return nil
}

func (plan *filePlan) editOrExplain(root, folder string, change func([]byte) ([]byte, error), explanation string) error {
	err := plan.edit(root, folder, change)
	if errors.Is(err, wiring.ErrUnexpectedShape) || errors.Is(err, wiring.ErrConflict) {
		plan.manual = append(plan.manual, explanation)
		return nil
	}
	return err
}

func (plan *filePlan) edit(root, folder string, change func([]byte) ([]byte, error)) error {
	sources, err := readPackage(root, folder)
	if err != nil {
		return err
	}
	for _, planned := range plan.files {
		if path.Dir(planned.Path) != folder {
			continue
		}
		sources = slices.DeleteFunc(sources, func(source models.File) bool { return source.Path == planned.Path })
		sources = append(sources, planned)
	}
	failure := fmt.Errorf("%s: %w", folder, wiring.ErrUnexpectedShape)
	for _, source := range sources {
		changed, err := change(source.Content)
		if errors.Is(err, wiring.ErrUnexpectedShape) {
			failure = fmt.Errorf("%s: %w", source.Path, err)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", source.Path, err)
		}
		if string(changed) != string(source.Content) {
			plan.replace(models.File{Path: source.Path, Content: changed, Update: true})
		}
		return nil
	}
	return failure
}

func (plan *filePlan) replace(file models.File) {
	for index, planned := range plan.files {
		if planned.Path == file.Path {
			plan.files[index].Content = file.Content
			return
		}
	}
	plan.files = append(plan.files, file)
}
