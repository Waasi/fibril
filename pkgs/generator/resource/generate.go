package resource

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

func (request Request) Plan() (Plan, error) {
	if request.Route != nil && len(request.Actions) != 1 {
		return Plan{}, ErrRouteForMany
	}
	existing, err := request.existingActions()
	if err != nil {
		return Plan{}, err
	}
	added := slices.DeleteFunc(slices.Clone(request.Actions), func(action models.Action) bool {
		_, exists := existingField(existing, action)
		return exists
	})
	if err := checkViews(added); err != nil && len(request.Formats) > 0 {
		return Plan{}, err
	}
	actionFiles, err := request.actionFiles(existing)
	if err != nil {
		return Plan{}, err
	}
	shared, err := request.sharedFiles(added, existing != nil)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Files: append(shared, actionFiles...), RoutesFile: request.path("routers", "routes.go")}
	if existing != nil || request.SkipRoutes {
		described, err := request.scaffoldRoutes(added, existing == nil && !request.SkipRoutes)
		if err != nil {
			return Plan{}, err
		}
		for _, action := range described.Actions {
			plan.RouteLines = append(plan.RouteLines, action.RouteLine())
		}
	}
	plan.Unlisted, err = request.unlistedFormats(len(added) > 0)
	return plan, err
}

func (request Request) unlistedFormats(hasAdded bool) ([]string, error) {
	routes, err := os.ReadFile(filepath.Join(request.Root, request.path("routers", "routes.go")))
	if errors.Is(err, fs.ErrNotExist) || !hasAdded {
		return nil, nil
	}
	if err != nil || !bytes.Contains(routes, []byte("conventions.Negotiate(")) {
		return nil, err
	}
	var unlisted []string
	for _, format := range request.Formats {
		if names := scaffold.MediaTypes(format); !bytes.Contains(routes, []byte(names)) {
			unlisted = append(unlisted, names)
		}
	}
	return unlisted, nil
}

func (request Request) scaffold(actions []models.Action) scaffold.Resource {
	resource := scaffold.Resource{Module: request.Module, Resource: request.Resource, Formats: request.Formats, RequiresUser: request.RequiresUser}
	for _, action := range actions {
		route := action.Route()
		if request.Route != nil {
			route = *request.Route
		}
		resource.Actions = append(resource.Actions, scaffold.Action{Action: action, Resource: request.Resource, Route: route})
	}
	return resource
}

func (request Request) existingActions() ([]string, error) {
	source, err := os.ReadFile(filepath.Join(request.Root, request.path("handlers", "types.go")))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return handlerFields(source, request.handlerType())
}

func (request Request) sharedFiles(added []models.Action, exists bool) ([]models.File, error) {
	if exists && len(added) == 0 {
		return nil, nil
	}
	described, err := request.scaffoldRoutes(added, !exists && !request.SkipRoutes)
	if err != nil {
		return nil, err
	}
	rendered, err := described.SharedFiles()
	if err != nil {
		return nil, err
	}
	files := make([]models.File, 0, len(rendered))
	for _, file := range rendered {
		folder := path.Dir(path.Dir(file.Path))
		if folder == "routers" && (exists || request.SkipRoutes) {
			continue
		}
		if exists {
			if file, err = request.merge(file, added); err != nil {
				return nil, err
			}
		}
		files = append(files, file)
	}
	return files, nil
}

func (request Request) merge(file models.File, added []models.Action) (models.File, error) {
	current, err := os.ReadFile(filepath.Join(request.Root, filepath.FromSlash(file.Path)))
	if errors.Is(err, fs.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return models.File{}, err
	}
	switch {
	case file.Path == request.path("handlers", "types.go"):
		file.Content, err = addFields(current, request.handlerType(), added)
	case file.Path == request.path("handlers", "new.go"):
		file.Content, err = addValues(current, request.handlerType(), added)
	case path.Ext(file.Path) == ".templ":
		file.Content = appendTempl(current, file.Content)
	default:
		file.Content, err = appendDeclarations(current, file.Content)
	}
	file.Update = true
	if err != nil {
		return models.File{}, fmt.Errorf("%s: %w", file.Path, err)
	}
	return file, nil
}

func (request Request) path(folder, filename string) string {
	return path.Join(folder, request.Resource.Package(), filename)
}

func (request Request) handlerType() string {
	return request.Resource.Type() + "Handler"
}

func checkViews(actions []models.Action) error {
	owners := map[string]string{}
	for _, action := range actions {
		if owner, taken := owners[action.View()]; taken {
			return fmt.Errorf("%w: %s and %s both use %s", ErrDuplicateView, owner, action.Name(), action.View())
		}
		owners[action.View()] = action.Name()
	}
	return nil
}
