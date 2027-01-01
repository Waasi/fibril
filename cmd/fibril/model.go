package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
)

const fieldHelp = `Fields look like name:type. Without a type, a field is a string.

Types: string, text, int, int32, int64, float, decimal, bool, time, id, map, any,
image, audio, video, file (uploads), ref (another model), []type (a list), {...} (a subdocument), []{...} (a list of subdocuments).
End a field with ! if it's required, or ? if it's optional.
Put fields that contain ?, [] or {} in single quotes, or the shell changes them.`

type modelOptions struct {
	*engine.Options
	version    string
	collection string
	skipTests  bool
}

func newGenerateModelCommand(shared *engine.Options) *cobra.Command {
	options := modelOptions{Options: shared, version: currentVersion()}
	command := &cobra.Command{
		Use:     "model <name> <field>...",
		Short:   "Generate a model, its store and its indexes",
		Long:    "Generate a model, its store and its indexes.\n\n" + fieldHelp,
		Example: "  fibril g model invoice title:string! total:int company:ref 'notes:text?'\n  fibril g model order 'lines:[]{product:ref,qty:int!}' 'address:{street,city}?'",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			return generateModel(command, args[0], args[1:], options)
		},
	}
	command.Flags().BoolVar(&options.skipTests, "skip-tests", false, skipTestsHelp)
	command.Flags().StringVar(&options.collection, "collection", "", "collection name (default: the plural, such as invoiceItems)")
	return command
}

func newDestroyModelCommand(options *engine.Options) *cobra.Command {
	return &cobra.Command{
		Use:   "model <name>",
		Short: "Remove a model and its store, but not its data",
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
			paths, err := modelPaths(found.Root, model)
			if err != nil {
				return err
			}
			if err := warnAboutUsers(command, found, model, paths); err != nil {
				return err
			}
			return destroyFiles(command, found.Root, model.Name, paths, *options)
		},
	}
}

func generateModel(command *cobra.Command, name string, fields []string, options modelOptions) error {
	found, err := project.FindWithDatabase(".")
	if err != nil {
		return err
	}
	if err := found.CheckVersion(options.version); err != nil {
		return err
	}
	model, err := schema.NewModel(name, options.collection, fields)
	if err != nil {
		return err
	}
	if model.HasFiles() {
		if err := found.CheckStorageVersion(options.version); err != nil {
			return err
		}
	}
	files, err := scaffold.Model{Model: model, Module: found.Module}.Files()
	if err != nil {
		return err
	}
	current, err := readProjectFile(found.Root, path.Join("pkgs", "models", model.Package, "types.go"))
	if err != nil {
		return err
	}
	isDifferent, err := hasOtherFields(current, found.Module, model)
	if err != nil {
		return err
	}
	isKept := current != nil && isDifferent && !options.Force
	if options.skipTests || isKept {
		files = scaffold.WithoutTests(files)
	}
	report, err := writeGenerated(command, found.Root, files, *options.Options)
	if err != nil {
		return err
	}
	if len(report.Created) > 0 {
		report.Updated = append(report.Updated, slices.DeleteFunc(roots.DatabasePaths(found.Config.Database), isMigrationList)...)
	}
	printReport(command, report, options.DryRun)
	switch {
	case isKept:
		printLine(command, "\nThe model already exists with other fields, so it was kept and got no tests. Edit it, or pass --force to replace it.")
	case len(report.Skipped) > 0:
		printLine(command, "\nThe model already exists. Edit it, or pass --force to replace it.")
	}
	if model.HasFiles() {
		printLine(command, fmt.Sprintf("\nThe model has files. Run fibril g storage, then save and delete its records with files.New[%s.%s](deps.Storage), which checks their files and deletes the ones you replace. The package is %s.", model.Package, model.Name, filesPackage))
	}
	return warnAboutChangedModel(command, found, model, report, nil)
}

func modelSource(root string, model schema.Model) ([]byte, error) {
	names, err := filepath.Glob(filepath.Join(root, "pkgs", "models", model.Package, "*.go"))
	if err != nil {
		return nil, err
	}
	var source []byte
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		source = slices.Concat(source, content, []byte("\n"))
	}
	return source, nil
}

func hasOtherFields(current []byte, module string, model schema.Model) (bool, error) {
	files, err := scaffold.Model{Model: model, Module: module}.Files()
	if err != nil {
		return false, err
	}
	declaration := path.Join("pkgs", "models", model.Package, "types.go")
	generated := files[slices.IndexFunc(files, func(file models.File) bool { return file.Path == declaration })].Content
	_, structs, _ := strings.Cut(string(generated), "\ntype ")
	return slices.ContainsFunc(strings.SplitAfter(structs, "\n}\n"), func(declared string) bool {
		return !strings.Contains(string(current)+"\n", strings.TrimLeft(declared, "\n"))
	}), nil
}

func warnAboutUsers(command *cobra.Command, found project.Project, model schema.Model, removed []string) error {
	users, err := roots.ModelUsers(found.Root, found.Module, model.Package, removed)
	if err != nil || len(users) == 0 {
		return err
	}
	printLine(command, "Warning: these files use the "+model.Name+" model and will stop compiling:\n  "+strings.Join(users, "\n  ")+"\n")
	return nil
}

func warnAboutChangedModel(command *cobra.Command, found project.Project, model schema.Model, report models.Report, ignored []string) error {
	if !slices.Contains(report.Overwritten, path.Join("pkgs", "models", model.Package, "types.go")) {
		return nil
	}
	paths, err := modelPaths(found.Root, model)
	if err != nil {
		return err
	}
	users, err := roots.ModelUsers(found.Root, found.Module, model.Package, append(paths, ignored...))
	if err != nil || len(users) == 0 {
		return err
	}
	printLine(command, "\nWarning: the "+model.Name+" model changed. Check that the files that use it still compile:\n  "+strings.Join(users, "\n  "))
	return nil
}

func modelPaths(root string, model schema.Model) ([]string, error) {
	paths := []string{path.Join("pkgs", "models", model.Package), path.Join("pkgs", "mongo", model.Package+".go"), path.Join("pkgs", "mongo", model.Package+"_test.go")}
	finders, err := fs.Glob(os.DirFS(root), path.Join("pkgs", "mongo", model.Package+"_*_test.go"))
	return append(paths, finders...), err
}

func isMigrationList(name string) bool {
	return path.Dir(name) == "pkgs/db/migrations"
}
