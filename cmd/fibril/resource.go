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

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
)

type resourceOptions struct {
	*engine.Options
	collection string
	skipModel  bool
}

func newGenerateResourceCommand(shared *engine.Options) *cobra.Command {
	options := resourceOptions{Options: shared}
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
			return destroyFiles(command, found.Root, model.Name, append(resource.Paths(crud.Resource), modelPaths(model)...), *options)
		},
	}
}

func generateResource(command *cobra.Command, name string, fields []string, options resourceOptions) error {
	found, err := project.FindWithDatabase(".")
	if err != nil {
		return err
	}
	formats := slices.DeleteFunc(slices.Clone(found.Config.Formats), func(format models.Format) bool { return format == models.XML })
	if len(formats) == 0 {
		return errors.New("resources answer in html and json: add one of them to the formats in fibril.json")
	}
	model, err := schema.NewModel(name, options.collection, fields)
	if err != nil {
		return err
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
	files, err := resourceFiles(found, model, crud, options)
	if err != nil {
		return err
	}
	report, err := writeGenerated(command, found.Root, files, *options.Options)
	if err != nil {
		return err
	}
	if len(report.Created) > 0 {
		report.Updated = append(report.Updated, changedRoots(files, report.Created)...)
		report.Updated = append(report.Updated, slices.DeleteFunc(roots.DatabasePaths(found.Config.Database), isMigrationList)...)
	}
	printReport(command, report, options.DryRun)
	for _, reference := range missing {
		printLine(command, fmt.Sprintf("\nThere is no %s model yet, so %s asks for an ID. For a select, generate %s, then run this again with --force.",
			reference.Target, reference.Path, reference.Target))
	}
	if !options.DryRun {
		printLine(command, "\nNext steps:\n  fibril db:migrate\n  fibril server\n\nThen open "+crud.Path())
	}
	return nil
}

func resourceFiles(found project.Project, model schema.Model, crud scaffold.Crud, options resourceOptions) ([]models.File, error) {
	modelFiles, err := scaffold.Model{Model: model, Module: found.Module}.Files()
	if err != nil {
		return nil, err
	}
	pages, err := crud.Files()
	if err != nil {
		return nil, err
	}
	if options.skipModel {
		if _, err := os.Stat(filepath.Join(found.Root, "pkgs", "models", model.Package)); err != nil {
			return nil, fmt.Errorf("there is no %s model to keep: leave out --skip-model to generate it", model.Name)
		}
		return pages, nil
	}
	for _, file := range modelFiles {
		current, err := os.ReadFile(filepath.Join(found.Root, filepath.FromSlash(file.Path)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && !options.Force && !bytes.Equal(current, file.Content) {
			return nil, fmt.Errorf("%s exists and is different: pass --skip-model to keep it, or --force to replace it", file.Path)
		}
	}
	return append(modelFiles, pages...), nil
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
	folder := "pkgs/models/" + model.Package
	index := slices.IndexFunc(files, func(file models.File) bool { return path.Dir(file.Path) == folder })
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
