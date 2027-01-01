package scaffold

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/models"
)

func (project Project) Files() ([]models.File, error) {
	values := project.values()
	files, err := render("templates/project", values)
	if err != nil {
		return nil, err
	}
	instructions, err := project.InstructionFiles()
	if err != nil {
		return nil, err
	}
	files = append(files, instructions...)
	support := Support{Name: project.Name, Module: project.Module, Formats: project.Formats, Mongo: values.Mongo, CrossOrigin: values.Mongo, Components: values.Mongo && values.HTML(), Pinger: true}
	shared, err := support.Files()
	if err != nil {
		return nil, err
	}
	files = append(files, shared...)
	if !values.Mongo {
		return withFormats(files, project.Formats), nil
	}
	files = slices.DeleteFunc(files, func(file models.File) bool { return strings.HasPrefix(file.Path, "pkgs/heartbeat/") })
	added, err := render("templates/mongo", values)
	if !values.Compose {
		added = slices.DeleteFunc(added, func(file models.File) bool { return file.Path == "compose.yaml" })
	}
	files = withFormats(append(files, added...), project.Formats)
	if err != nil || !values.HTML() {
		return files, err
	}
	components, err := project.ComponentFiles()
	return append(files, components...), err
}

func (project Project) values() projectValues {
	return projectValues{
		formatValues:    formatValues{project.Formats},
		Name:            project.Name,
		Module:          project.Module,
		FibrilVersion:   project.FibrilVersion,
		FibrilSource:    project.FibrilSource,
		GoVersion:       GoVersion,
		FiberVersion:    FiberVersion,
		FiberCLIVersion: FiberCLIVersion,
		TemplVersion:    TemplVersion,
		MongoVersion:    MongoVersion,
		Mongo:           project.Database == models.Mongo,
		Compose:         project.Compose,
		DatabaseName:    databaseName(project.Name),
	}
}

func (project Project) ComponentFiles() ([]models.File, error) {
	return render("templates/components", project)
}

func (FileComponents) Files() ([]models.File, error) {
	return render("templates/filecomponents", nil)
}

func (support Support) Files() ([]models.File, error) {
	files, err := render("templates/support", support)
	return withFormats(files, support.Formats), err
}

func (support Support) HTML() bool {
	return formatValues{support.Formats}.HTML()
}

func (support Support) JSON() bool {
	return formatValues{support.Formats}.JSON()
}

func (support Support) XML() bool {
	return formatValues{support.Formats}.XML()
}

func (model Model) Files() ([]models.File, error) {
	files, err := render("templates/model", model)
	if err != nil {
		return nil, err
	}
	sample, err := model.SampleFiles()
	return append(files, sample...), err
}

func (email Email) Files() ([]models.File, error) {
	files, err := render("templates/email", email)
	return withTempl(files, email.HTML), err
}

func (email Email) Subject() string {
	words := strings.ReplaceAll(email.Name(), "_", " ")
	return strings.ToUpper(words[:1]) + words[1:]
}

func (auth Auth) Files() ([]models.File, error) {
	files, err := withoutPages("templates/auth", auth.HTML, auth)
	return withTempl(slices.DeleteFunc(files, func(file models.File) bool { return !auth.JSON && tokenFiles[file.Path] }), auth.HTML || auth.HTMLEmail), err
}

func (auth ClerkAuth) Files() ([]models.File, error) {
	return withoutPages("templates/authclerk", auth.HTML, auth)
}

func withoutPages(folder string, hasPages bool, values any) ([]models.File, error) {
	files, err := render(folder, values)
	if err != nil || hasPages {
		return files, err
	}
	only, err := render(folder+"api", values)
	return append(slices.DeleteFunc(files, func(file models.File) bool {
		isReplaced := slices.ContainsFunc(only, func(other models.File) bool { return other.Path == file.Path })
		return isReplaced || pageFiles[file.Path] || strings.HasPrefix(path.Base(file.Path), "show_sign_")
	}), only...), err
}

func (support EmailSupport) Files() ([]models.File, error) {
	files, err := render("templates/emailsupport", support)
	return withTempl(files, support.HTML), err
}

func (support StorageSupport) Files() ([]models.File, error) {
	return render("templates/storagesupport", support)
}

func (migration Migration) Files() ([]models.File, error) {
	return render("templates/migration", migration)
}

func (change AuthSwitch) Files() ([]models.File, error) {
	return render("templates/switch", change)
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
		Path:         "/" + resource.Resource.Collection(),
		accessValues: accessValues{resource.RequiresUser},
		Actions:      resource.Actions,
	}
}

func (action Action) HasID() bool {
	return action.Route.HasID()
}

func (action Action) Field() string {
	return cmp.Or(action.Spelling, action.Action.Field())
}

func (action Action) Function() string {
	return cmp.Or(action.Builder, action.Action.Function())
}

func (action Action) View() string {
	if view := action.Action.View(); view != action.Action.Field() {
		return view
	}
	return action.Field()
}

func (action Action) IsUnknown() bool {
	return action.NeedsTest || !action.Route.HasExample()
}

func (action Action) ExpectedStatus(success int) int {
	return cmp.Or(action.Status, success)
}

func (action Action) RouteLine() string {
	if action.Access == "" {
		return action.Route.Line(action.Resource, action.Action)
	}
	return action.Route.Line(action.Resource, action.Action, action.Access)
}

func (action Action) Title() string {
	words := strings.ReplaceAll(action.Name(), "_", " ")
	return strings.ToUpper(words[:1]) + words[1:]
}

func (values resourceValues) UsesConventions() bool {
	return len(values.Formats) > 0 || slices.ContainsFunc(values.Actions, func(action Action) bool { return action.Access == PublicAccess })
}

func (values accessValues) Access() string {
	if values.RequiresUser {
		return UserAccess
	}
	return PublicAccess
}

func (values accessValues) Deps() string {
	return testDeps(values.RequiresUser)
}

func (action Action) Deps() string {
	return testDeps(action.IsSignedIn)
}

func testDeps(isSignedIn bool) string {
	if isSignedIn {
		return "typestest.NewSignedInDeps()"
	}
	return "typestest.NewDeps()"
}

func (values formatValues) HTML() bool {
	return slices.Contains(values.Formats, models.HTML)
}

func (values formatValues) JSON() bool {
	return slices.Contains(values.Formats, models.JSON)
}

func MediaTypes(format models.Format) string {
	return mediaTypes[format]
}

func (values formatValues) MediaTypes() string {
	var names []string
	for _, format := range values.Formats {
		names = append(names, mediaTypes[format])
	}
	return strings.Join(names, ", ")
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

func databaseName(project string) string {
	name := strings.Trim(unsafeInDatabaseName.ReplaceAllString(project, "_"), "_")
	if name == "" {
		return "app"
	}
	if systemDatabases[strings.ToLower(name)] {
		return name + "_app"
	}
	return name[:min(len(name), maximumDatabaseName)]
}

func withFormats(files []models.File, formats []models.Format) []models.File {
	return slices.DeleteFunc(files, func(file models.File) bool {
		return strings.HasPrefix(file.Path, "views/") && !isWanted(path.Base(file.Path), formats)
	})
}

func withTempl(files []models.File, hasTempl bool) []models.File {
	return slices.DeleteFunc(files, func(file models.File) bool {
		return !hasTempl && strings.HasSuffix(file.Path, ".templ")
	})
}

func isWanted(filename string, formats []models.Format) bool {
	if filename == "types.go" || filename == uploadViews {
		return len(formats) > 0
	}
	return slices.ContainsFunc(formats, func(format models.Format) bool {
		return format.ViewFilename() == filename || string(format)+"_test.go" == filename
	})
}
