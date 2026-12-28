package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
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
	app, err := readProjectFile(found.Root, "routers/app.go")
	if err != nil {
		return nil, err
	}
	declared, err := readProjectFile(found.Root, "types/types.go")
	if err != nil {
		return nil, err
	}
	hasComponents := isFolder(found.Root, "views", "components") ||
		slices.ContainsFunc(written, func(file models.File) bool { return path.Dir(file.Path) == "views/components" })
	formats := slices.DeleteFunc(errorPageFormats(found), func(format models.Format) bool { return hasOwnErrorPage(app, format) })
	support := scaffold.Support{
		Name:        filepath.Base(found.Root),
		Module:      found.Module,
		Formats:     formats,
		Mongo:       found.Config.Database == models.Mongo,
		CrossOrigin: isFolder(found.Root, "middlewares", "crossorigin"),
		Components:  hasComponents,
		Pinger:      pingerDependency.Match(declared),
	}
	rendered, err := support.Files()
	if err != nil {
		return nil, err
	}
	var files []models.File
	for _, file := range rendered {
		current, err := readProjectFile(found.Root, file.Path)
		if err != nil {
			return nil, err
		}
		switch {
		case path.Dir(file.Path) == "views/errorpages" && app != nil && !bytes.Contains(app, []byte("errorpages.")):
			continue
		case current == nil:
			files = append(files, file)
			continue
		case file.Path == "routers/app.go":
			file.Content = offerErrorPages(current, support.Formats)
		case file.Path == "views/errorpages/types.go":
			if file.Content, err = missingErrorTypes(support, current); err != nil {
				return nil, err
			}
		default:
			continue
		}
		if file.Update = !bytes.Equal(current, file.Content); file.Update {
			files = append(files, file)
		}
	}
	isErrorPage := func(file models.File) bool { return file.Path == "views/errorpages/html.templ" }
	if !hasComponents || !slices.ContainsFunc(files, isErrorPage) {
		return files, nil
	}
	components, err := missingComponents(found)
	return append(files, components...), err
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

func offerErrorPages(app []byte, formats []models.Format) []byte {
	before, list, hasList := bytes.Cut(app, []byte(errorFormatList))
	offered, after, isClosed := bytes.Cut(list, []byte("\n\t}\n"))
	if !hasList || !isClosed || !bytes.Contains(before, []byte("\tdata := errorpages.ShowData{")) {
		return app
	}
	lines := strings.Split(string(offered), "\n")
	for _, line := range unofferedErrorPages(app, formats) {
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

func missingErrorTypes(support scaffold.Support, current []byte) ([]byte, error) {
	support.Formats = slices.DeleteFunc(slices.Clone(support.Formats), func(format models.Format) bool {
		declared := map[models.Format]string{models.JSON: "type ShowResponse ", models.XML: "type ShowDocument "}[format]
		return bytes.Contains(current, []byte(declared))
	})
	if len(support.Formats) == 0 {
		return current, nil
	}
	files, err := support.Files()
	if err != nil {
		return nil, err
	}
	index := slices.IndexFunc(files, func(file models.File) bool { return file.Path == "views/errorpages/types.go" })
	return resource.AddDeclarations(current, files[index].Content)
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
