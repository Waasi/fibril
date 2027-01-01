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

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
)

type resourceOptions struct {
	*engine.Options
	version    string
	collection string
	skipModel  bool
	skipTests  bool
}

func newGenerateResourceCommand(shared *engine.Options) *cobra.Command {
	options := resourceOptions{Options: shared, version: currentVersion()}
	command := &cobra.Command{
		Use:     "resource <name> <field>...",
		Aliases: []string{"scaffold"},
		Short:   "Generate a model with pages to list, show, create, edit and delete it",
		Long:    "Generate a model with handlers, routes and views to list, show, create, edit and delete it.\n\n" + fieldHelp,
		Example: "  fibril g resource company name:string!\n  fibril g resource invoice title:string! total:int company:ref 'notes:text?'",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			return generateResource(command, args[0], args[1:], options)
		},
	}
	command.Flags().StringVar(&options.collection, "collection", "", "collection name (default: the plural, such as invoiceItems)")
	command.Flags().BoolVar(&options.skipTests, "skip-tests", false, skipTestsHelp)
	command.Flags().BoolVar(&options.skipModel, "skip-model", false, "keep the model that exists: pass the fields to show on its pages")
	return command
}

func newDestroyResourceCommand(options *engine.Options) *cobra.Command {
	return &cobra.Command{
		Use:   "resource <name>",
		Short: "Remove a resource's model, handler, views and routes, but not its data",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			found, err := project.FindWithDatabase(".")
			if err != nil {
				return err
			}
			model, err := schema.NewModel(args[0], "", nil)
			if err != nil {
				return err
			}
			crud, err := scaffold.NewCrud(found.Module, model, found.Config.Formats, nil)
			if err != nil {
				return err
			}
			if err := checkWholeResource(found.Root, model, crud); err != nil {
				return err
			}
			modelFiles, err := modelPaths(found.Root, model)
			if err != nil {
				return err
			}
			paths := append(resource.Paths(crud.Resource), modelFiles...)
			if err := warnAboutUsers(command, found, model, paths); err != nil {
				return err
			}
			return destroyFiles(command, found.Root, model.Name, paths, *options)
		},
	}
}

func generateResource(command *cobra.Command, name string, fields []string, options resourceOptions) error {
	found, err := project.FindWithDatabase(".")
	if err != nil {
		return err
	}
	if err := found.CheckAccessVersion(options.version); err != nil {
		return err
	}
	formats := slices.DeleteFunc(slices.Clone(found.Config.Formats), func(format models.Format) bool { return format == models.XML })
	if len(formats) == 0 {
		return errors.New("resources answer in html and json: add one of them to the formats in fibril.json")
	}
	if slices.Contains(formats, models.HTML) && !slices.Contains(found.Tools, toolchain.TemplTool) {
		return errors.New("html pages need templ, which this project doesn't have, so nothing was written: add this line to cmd/server/generate.go, below the other one\n  " + templDirective + "\nthen run\n  go get -tool " + toolchain.TemplTool)
	}
	model, err := schema.NewModel(name, options.collection, fields)
	if err != nil {
		return err
	}
	current, err := modelSource(found.Root, model)
	if err != nil {
		return err
	}
	if options.skipModel {
		model = model.WithRulesOf(current)
	}
	known, err := knownModels(found, model, options.skipModel)
	if err != nil {
		return err
	}
	references, missing := resolveReferences(known, model)
	crud, err := scaffold.NewCrud(found.Module, model, formats, references)
	if err != nil {
		return err
	}
	if crud.RequiresUser, err = signsIn(found.Root, options.skipTests); err != nil {
		return err
	}
	if crud.RequiresUser && !options.skipTests {
		if err := checkSignInPage(found, formats); err != nil {
			return err
		}
	}
	if options.skipModel {
		if crud.IsPartial, err = hasOtherFields(current, found.Module, model); err != nil {
			return err
		}
	}
	isUntested := crud.IsPartial && !hasSample(found, model)
	storage, err := storageForModel(found, model, options.version, options.skipTests)
	if err != nil {
		return err
	}
	files, err := resourceFiles(found, model, crud, options, storage)
	if err != nil {
		return err
	}
	leftovers, err := removeLeftovers(found.Root, crud, options)
	if err != nil {
		return err
	}
	report, err := writeGenerated(command, found.Root, files, *options.Options)
	if err != nil {
		return err
	}
	report.Deleted = leftovers.Stale.Files
	if len(report.Created) > 0 {
		report.Updated = append(report.Updated, changedRoots(files, report.Created)...)
		report.Updated = append(report.Updated, slices.DeleteFunc(roots.DatabasePaths(found.Config.Database), isMigrationList)...)
	}
	printReport(command, report, options.DryRun)
	if storage != nil {
		storage.explain(command, found.Root)
	}
	if err := printForceWarnings(command, found, model, crud, report, leftovers.Kept); err != nil {
		return err
	}
	if isUntested && !options.skipTests {
		printLine(command, "\nThe "+model.Name+" model has other fields than these pages and no sample record, so they got no tests. make lint prints the command that writes starting ones.")
	}
	if err := printAppHint(command, found, report); err != nil {
		return err
	}
	for _, reference := range missing {
		printLine(command, fmt.Sprintf("\nThere is no %s model yet, so %s asks for an ID. For a select, generate %s, then run this again with --force.",
			reference.Target, reference.Path, reference.Target))
	}
	if crud.HTML() && !options.DryRun && !isFile(found.Root, "views", crud.Package(), "html_templ.go") {
		return errors.New("the pages were written but not compiled: add this line to cmd/server/generate.go, below the other one\n  " + templDirective + "\nthen run make generate")
	}
	if !options.DryRun {
		printLine(command, "\nNext steps:\n  fibril db:migrate\n  fibril server\n\nThen open "+crud.Path())
	}
	return nil
}

func removeLeftovers(root string, crud scaffold.Crud, options resourceOptions) (resource.Leftovers, error) {
	if !options.Force {
		return resource.Leftovers{}, nil
	}
	replaceable, err := crud.ReplaceablePaths()
	if err != nil {
		return resource.Leftovers{}, err
	}
	needed, err := crud.Files()
	if err != nil {
		return resource.Leftovers{}, err
	}
	lock, err := lockfile.Read(root)
	if err != nil {
		return resource.Leftovers{}, err
	}
	leftovers, err := resource.FindLeftovers(root, resource.Paths(crud.Resource), needed, replaceable, lock)
	if err != nil {
		return resource.Leftovers{}, err
	}
	if edited := leftovers.Stale.Edited; len(edited) > 0 {
		return resource.Leftovers{}, fmt.Errorf("the resource no longer needs %s, but it has your changes, so nothing was written: move them, delete the file and run this again", edited[0])
	}
	if options.DryRun || len(leftovers.Stale.Files) == 0 {
		return leftovers, nil
	}
	if err := leftovers.Stale.Apply(root); err != nil {
		return resource.Leftovers{}, err
	}
	lock.Forget(leftovers.Stale.Files)
	return leftovers, lock.Save(root)
}

func printForceWarnings(command *cobra.Command, found project.Project, model schema.Model, crud scaffold.Crud, report models.Report, kept []string) error {
	if len(report.Overwritten)+len(report.Deleted) == 0 {
		return nil
	}
	if len(kept) > 0 {
		printLine(command, "\nWarning: these files are yours, so they were kept. Check that they still compile:\n  "+strings.Join(kept, "\n  "))
	}
	return warnAboutChangedModel(command, found, model, report, resource.Paths(crud.Resource))
}

func resourceFiles(found project.Project, model schema.Model, crud scaffold.Crud, options resourceOptions, storage *storagePlan) ([]models.File, error) {
	described := scaffold.Model{Model: model, Module: found.Module}
	modelFiles, err := described.Files()
	if err != nil {
		return nil, err
	}
	pages, err := crud.Files()
	if err != nil {
		return nil, err
	}
	files := append(modelFiles, pages...)
	if options.skipModel {
		files = pages
		if _, err := os.Stat(filepath.Join(found.Root, "pkgs", "models", model.Package)); err != nil {
			return nil, fmt.Errorf("there is no %s model to keep: leave out --skip-model to generate it", model.Name)
		}
		switch {
		case hasSample(found, model):
		case crud.IsPartial:
			files = scaffold.WithoutTests(pages)
		default:
			if modelFiles, err = described.SampleFiles(); err != nil {
				return nil, err
			}
			files = append(modelFiles, pages...)
		}
	}
	if crud.HTML() {
		components, err := missingComponents(found)
		if err != nil {
			return nil, err
		}
		files = append(files, components...)
	}
	if storage != nil {
		files = append(files, storage.files...)
		components, err := missingFileComponents(found, crud)
		if err != nil {
			return nil, err
		}
		files = append(files, components...)
	}
	if files, err = withSupport(found, files, options.skipTests); err != nil {
		return nil, err
	}
	if options.Force {
		return files, nil
	}
	for _, file := range files {
		current, err := os.ReadFile(filepath.Join(found.Root, filepath.FromSlash(file.Path)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err != nil || file.Update || bytes.Equal(current, file.Content) {
			continue
		}
		if slices.ContainsFunc(modelFiles, func(other models.File) bool { return other.Path == file.Path }) {
			return nil, fmt.Errorf("%s exists and is different: pass --skip-model to keep the model, or --force to replace every file of the resource", file.Path)
		}
		return nil, fmt.Errorf("%s exists and is different, so nothing was written: pass --force to replace every file of the resource", file.Path)
	}
	return files, nil
}

func hasSample(found project.Project, model schema.Model) bool {
	return isFolder(found.Root, "pkgs", "models", model.Package, model.Package+"test")
}

func checkWholeResource(root string, model schema.Model, crud scaffold.Crud) error {
	hasModel := isFolder(root, "pkgs", "models", model.Package)
	hasHandler := isFolder(root, "handlers", crud.Package())
	switch {
	case hasModel && !hasHandler:
		return fmt.Errorf("%s has a model but no handler, so it isn't a resource: use fibril d model %s", model.Name, crud.Resource.Name())
	case hasHandler && !hasModel:
		return fmt.Errorf("%s has a handler but no model, so it isn't a resource: use fibril d handler %s", model.Name, crud.Resource.Name())
	}
	return nil
}

func isFile(root string, elements ...string) bool {
	info, err := os.Stat(filepath.Join(append([]string{root}, elements...)...))
	return err == nil && !info.IsDir()
}

func isFolder(root string, elements ...string) bool {
	info, err := os.Stat(filepath.Join(append([]string{root}, elements...)...))
	return err == nil && info.IsDir()
}

func knownModels(found project.Project, model schema.Model, skipModel bool) ([]roots.Model, error) {
	known, err := roots.Models(found.Root)
	if err != nil || skipModel {
		return known, err
	}
	files, err := scaffold.Model{Model: model, Module: found.Module}.Files()
	if err != nil {
		return nil, err
	}
	declaration := path.Join("pkgs", "models", model.Package, "types.go")
	index := slices.IndexFunc(files, func(file models.File) bool { return file.Path == declaration })
	generated, err := roots.ParseModel(model.Package, model.Name, files[index].Content)
	if err != nil {
		return nil, err
	}
	known = slices.DeleteFunc(known, func(other roots.Model) bool { return other.Type == model.Name })
	return append(known, generated), nil
}

func resolveReferences(known []roots.Model, model schema.Model) ([]scaffold.Reference, []schema.Reference) {
	var resolved []scaffold.Reference
	var missing []schema.Reference
	for _, reference := range model.References() {
		if index := slices.IndexFunc(resolved, func(other scaffold.Reference) bool { return other.Type == reference.Target }); index >= 0 {
			resolved[index].Paths = append(resolved[index].Paths, reference.Path)
			continue
		}
		index := slices.IndexFunc(known, func(other roots.Model) bool { return other.Type == reference.Target })
		if index < 0 {
			missing = append(missing, reference)
			continue
		}
		target := known[index]
		resolved = append(resolved, scaffold.Reference{
			Type: target.Type, Package: target.Package, Plural: target.Plural(), Label: target.Label, LabelKey: target.LabelKey, Paths: []string{reference.Path},
		})
	}
	return resolved, missing
}
