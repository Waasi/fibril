package scaffold

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/models"
)

func (project Project) Files() ([]models.File, error) {
	files, err := render("templates/project", projectValues{
		formatValues:    formatValues{project.Formats},
		Name:            project.Name,
		Module:          project.Module,
		FibrilVersion:   project.FibrilVersion,
		FibrilSource:    project.FibrilSource,
		GoVersion:       GoVersion,
		FiberVersion:    FiberVersion,
		FiberCLIVersion: FiberCLIVersion,
		TemplVersion:    TemplVersion,
	})
	return withFormats(files, project.Formats), err
}

func (resource Resource) SharedFiles() ([]models.File, error) {
	files, err := render("templates/resource", resource.values())
	return withFormats(files, resource.Formats), err
}

func (resource Resource) ActionFiles() ([]models.File, error) {
	var files []models.File
	for _, action := range resource.Actions {
		rendered, err := render("templates/action", actionValues{resource.values(), action})
		if err != nil {
			return nil, err
		}
		files = append(files, rendered...)
	}
	return files, nil
}

func (resource Resource) values() resourceValues {
	return resourceValues{
		formatValues: formatValues{resource.Formats},
		Module:       resource.Module,
		Name:         resource.Resource.Name(),
		Package:      resource.Resource.Package(),
		Type:         resource.Resource.Type(),
		Actions:      resource.Actions,
	}
}

func (action Action) HasID() bool {
	return action.Route.HasID()
}

func (action Action) RouteLine() string {
	return action.Route.Line(action.Resource, action.Action)
}

func (action Action) Title() string {
	words := strings.ReplaceAll(action.Name(), "_", " ")
	return strings.ToUpper(words[:1]) + words[1:]
}

func (values formatValues) HTML() bool {
	return slices.Contains(values.Formats, models.HTML)
}

func (values formatValues) JSON() bool {
	return slices.Contains(values.Formats, models.JSON)
}

func (values formatValues) XML() bool {
	return slices.Contains(values.Formats, models.XML)
}

func render(folder string, values any) ([]models.File, error) {
	subtree, err := fs.Sub(templates, folder)
	if err != nil {
		return nil, err
	}
	return engine.Render(subtree, values)
}

func withFormats(files []models.File, formats []models.Format) []models.File {
	return slices.DeleteFunc(files, func(file models.File) bool {
		return strings.HasPrefix(file.Path, "views/") && !isWanted(path.Base(file.Path), formats)
	})
}

func isWanted(filename string, formats []models.Format) bool {
	if filename == "types.go" {
		return len(formats) > 0
	}
	return slices.ContainsFunc(formats, func(format models.Format) bool {
		return format.ViewFilename() == filename
	})
}
