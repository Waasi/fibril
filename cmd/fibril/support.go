package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
)

func withSupport(found project.Project, files []models.File, skipTests bool) ([]models.File, error) {
	missing, err := missingSupport(found, files)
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

func missingSupport(found project.Project, written []models.File) ([]models.File, error) {
	routers, err := readPackage(found.Root, "routers")
	if err != nil {
		return nil, err
	}
	declared, err := readProjectFile(found.Root, "types/types.go")
	if err != nil {
		return nil, err
	}
	hasMailer, err := declares(found.Root, mailerDependency, written)
	if err != nil {
		return nil, err
	}
	hasStorage, err := declares(found.Root, storageDependency, written)
	if err != nil {
		return nil, err
	}
	app := appSource(routers)
	hasComponents := isFolder(found.Root, "views", "components") ||
		slices.ContainsFunc(written, func(file models.File) bool { return path.Dir(file.Path) == "views/components" })
	support := scaffold.Support{
		Name:        filepath.Base(found.Root),
		Module:      found.Module,
		Formats:     slices.DeleteFunc(errorPageFormats(found), func(format models.Format) bool { return hasOwnErrorPage(app, format) }),
		Mongo:       found.Config.Database == models.Mongo,
		CrossOrigin: isFolder(found.Root, "middlewares", "crossorigin"),
		Components:  hasComponents,
		Pinger:      pingerDependency.Match(declared),
		Mailer:      hasMailer,
		Storage:     hasStorage,
	}
	rendered, err := support.Files()
	if err != nil {
		return nil, err
	}
	if app != nil && !bytes.Contains(app, []byte("errorpages.")) {
		rendered = slices.DeleteFunc(rendered, func(file models.File) bool { return path.Dir(file.Path) == errorPagesFolder })
	}
	files, err := undeclaredSupport(found.Root, rendered, app)
	if err != nil {
		return nil, err
	}
	for _, router := range routers {
		if updated := offerErrorPages(router.Content, unofferedErrorPages(app, support.Formats)); !bytes.Equal(updated, router.Content) {
			files = append(files, models.File{Path: router.Path, Content: updated, Update: true})
		}
	}
	isErrorPage := func(file models.File) bool { return file.Path == errorPagesFolder+"/html.templ" }
	if !hasComponents || !slices.ContainsFunc(files, isErrorPage) {
		return files, nil
	}
	components, err := missingComponents(found)
	return append(files, components...), err
}

func declares(root string, dependency wiring.Dependency, written []models.File) (bool, error) {
	sources, err := readPackage(root, "types")
	if err != nil {
		return false, err
	}
	for _, source := range append(sources, written...) {
		if path.Dir(source.Path) != "types" {
			continue
		}
		isDeclared, err := wiring.IsDeclared(source.Content, dependency)
		if errors.Is(err, wiring.ErrConflict) || errors.Is(err, wiring.ErrUnexpectedShape) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("%s: %w", source.Path, err)
		}
		if isDeclared {
			return true, nil
		}
	}
	return false, nil
}

func undeclaredSupport(root string, rendered []models.File, app []byte) ([]models.File, error) {
	var files []models.File
	var errorTypes *models.File
	used := [][]byte{app}
	for _, file := range rendered {
		if file.Path == errorTypesPath {
			errorTypes = &file
			continue
		}
		current, err := readProjectFile(root, file.Path)
		if err != nil {
			return nil, err
		}
		known, err := declaredIn(root, path.Dir(file.Path))
		if err != nil {
			return nil, err
		}
		if current != nil || slices.Contains(known, supportEntries[file.Path]) {
			continue
		}
		if file.Content, err = resource.WithoutDeclarations(file.Path, file.Content, known); err != nil {
			return nil, err
		}
		files = append(files, file)
		used = append(used, file.Content)
	}
	if errorTypes == nil {
		return files, nil
	}
	added, err := missingErrorTypes(root, *errorTypes, used)
	return append(files, added...), err
}

func missingErrorTypes(root string, types models.File, used [][]byte) ([]models.File, error) {
	sources, err := readPackage(root, errorPagesFolder)
	if err != nil {
		return nil, err
	}
	known, err := declaredIn(root, errorPagesFolder)
	if err != nil {
		return nil, err
	}
	for _, source := range sources {
		used = append(used, source.Content)
	}
	everything := bytes.Join(used, []byte("\n"))
	for _, name := range resource.DeclaredNames(types.Path, types.Content) {
		if !bytes.Contains(everything, []byte(name)) {
			known = append(known, name)
		}
	}
	if types.Content, err = resource.WithoutDeclarations(types.Path, types.Content, known); err != nil || types.Content == nil {
		return nil, err
	}
	current, err := readProjectFile(root, types.Path)
	if err != nil {
		return nil, err
	}
	if current != nil {
		types.Update = true
		if types.Content, err = resource.AddDeclarations(current, types.Content); err != nil {
			return nil, err
		}
	}
	return []models.File{types}, nil
}

func readPackage(root, folder string) ([]models.File, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(folder)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var files []models.File
	for _, entry := range entries {
		name := entry.Name()
		isSource := strings.HasSuffix(name, ".templ") || strings.HasSuffix(name, ".go")
		if entry.IsDir() || !isSource || strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_templ.go") {
			continue
		}
		content, err := readProjectFile(root, path.Join(folder, name))
		if err != nil {
			return nil, err
		}
		files = append(files, models.File{Path: path.Join(folder, name), Content: content})
	}
	return files, nil
}

func declaredIn(root, folder string) ([]string, error) {
	files, err := readPackage(root, folder)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, file := range files {
		names = append(names, resource.DeclaredNames(file.Path, file.Content)...)
	}
	return names, nil
}

func appSource(routers []models.File) []byte {
	isApp := func(file models.File) bool {
		return file.Path == "routers/app.go" || slices.Contains(resource.DeclaredNames(file.Path, file.Content), "NewApp")
	}
	if !slices.ContainsFunc(routers, isApp) {
		return nil
	}
	var source []byte
	for _, file := range routers {
		source = slices.Concat(source, file.Content, []byte("\n"))
	}
	return source
}

func errorPageFormats(found project.Project) []models.Format {
	formats := slices.DeleteFunc(slices.Clone(found.Config.Formats), func(format models.Format) bool {
		return format == models.HTML && !slices.Contains(found.Tools, toolchain.TemplTool)
	})
	if len(formats) == 0 {
		return []models.Format{models.JSON}
	}
	return formats
}

func offerErrorPages(app []byte, unoffered []string) []byte {
	before, list, hasList := bytes.Cut(app, []byte(errorFormatList))
	offered, after, isClosed := bytes.Cut(list, []byte("\n\t}\n"))
	if len(unoffered) == 0 || !hasList || !isClosed || !bytes.Contains(before, []byte("\tdata := errorpages.ShowData{")) {
		return app
	}
	lines := strings.Split(string(offered), "\n")
	for _, line := range unoffered {
		if strings.Contains(line, "conventions.HTML(") {
			lines = append([]string{line}, lines...)
		} else {
			lines = append(lines, line)
		}
	}
	return slices.Concat(before, []byte(errorFormatList+strings.Join(lines, "\n")+"\n\t}\n"), after)
}

func unofferedErrorPages(app []byte, formats []models.Format) []string {
	var lines []string
	for _, format := range formats {
		if bytes.Contains(app, []byte("errorpages.")) && !offersErrorPage(app, format) {
			lines = append(lines, "\t\tconventions."+format.Suffix()+"("+stockErrorPage(format)+"data)),")
		}
	}
	return lines
}

func offersErrorPage(app []byte, format models.Format) bool {
	return bytes.Contains(app, []byte("conventions."+format.Suffix()+"("))
}

func hasOwnErrorPage(app []byte, format models.Format) bool {
	return offersErrorPage(app, format) && !bytes.Contains(app, []byte(stockErrorPage(format)))
}

func stockErrorPage(format models.Format) string {
	return "errorpages.Show" + format.Suffix() + "("
}

func readProjectFile(root, name string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

func missingComponents(found project.Project) ([]models.File, error) {
	files, err := scaffold.Project{Name: filepath.Base(found.Root)}.ComponentFiles()
	if err != nil || !isFolder(found.Root, "views", "components") {
		return files, err
	}
	known, err := declaredIn(found.Root, "views/components")
	if err != nil || slices.Contains(known, "Page") {
		return nil, err
	}
	return slices.DeleteFunc(files, func(file models.File) bool { return path.Base(file.Path) != "page.templ" }), nil
}

func missingFileComponents(found project.Project, crud scaffold.Crud) ([]models.File, error) {
	if !crud.HTML() || !crud.ShowsFiles() {
		return nil, nil
	}
	known, err := declaredIn(found.Root, "views/components")
	if err != nil || slices.Contains(known, "FileField") {
		return nil, err
	}
	files, err := scaffold.FileComponents{}.Files()
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if isFile(found.Root, file.Path) {
			return nil, errors.New(file.Path + " exists but doesn't declare FileField: rename it first")
		}
	}
	return files, nil
}
