package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
)

type storageRequest struct {
	adapter   string
	version   string
	skipTests bool
}

type storageAdapter struct {
	source   string
	body     string
	settings []string
	advice   string
}

type storagePlan struct {
	filePlan
	hasOwnStorage bool
}

func newGenerateStorageCommand(shared *engine.Options) *cobra.Command {
	request := storageRequest{version: currentVersion()}
	command := &cobra.Command{
		Use:     "storage",
		Short:   "Set up where the app keeps files",
		Example: "  fibril g storage\n  fibril g storage --adapter s3\n  fibril g storage --adapter gcs",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return generateStorage(command, request, *shared)
		},
	}
	command.Flags().StringVar(&request.adapter, "adapter", diskAdapter, "set up an adapter: disk (a folder, for development), s3 (S3, R2, B2, MinIO and others like them) or gcs (Google Cloud Storage)")
	command.Flags().BoolVar(&request.skipTests, "skip-tests", false, skipTestsHelp)
	return command
}

func newCleanStorageCommand(options *engine.Options) *cobra.Command {
	return &cobra.Command{
		Use:   storage.CleanArgument,
		Short: "Remove uploads that were never saved",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			found, err := project.Find(".")
			if err != nil {
				return err
			}
			if err := checkCleaning(found.Root); err != nil {
				return err
			}
			if options.DryRun {
				printLine(command, "Would remove the uploads that were never saved and are older than STORAGE_CLEAN_AFTER, 24h by default.")
				return nil
			}
			return alreadyReported(runnerFor(command, found.Root).Run(command.Context(), "go", "run", "./cmd/server", storage.CleanArgument))
		},
	}
}

func checkCleaning(root string) error {
	isDeclared, err := declares(root, storageDependency, nil)
	if err != nil {
		return err
	}
	if !isDeclared {
		return errors.New("this project keeps no files: run fibril g storage first")
	}
	server, err := readPackage(root, "cmd/server")
	if err != nil {
		return err
	}
	users := slices.Clone(server)
	for index, file := range users {
		if users[index].Content, err = resource.WithoutDeclarations(file.Path, file.Content, []string{storageFunction}); err != nil {
			return fmt.Errorf("%s: %w", file.Path, err)
		}
	}
	used, err := identifiersIn(users)
	if err != nil {
		return err
	}
	all, err := identifiersIn(server)
	if err != nil {
		return err
	}
	usesGenerated := used[storageFunction] && all[cleaningFunction]
	if !usesGenerated && !used[cleaningFunction] {
		return errors.New("cmd/server doesn't clean the storage it uses, so this would start the server. Set Storage: " + generatedStorage + " in types.Deps{...}, or call this with your own storage before the server starts, and stop if it returns true:\n  storage." + cleaningFunction + "(context.Background(), store, os.Args[1:])")
	}
	return nil
}

func identifiersIn(sources []models.File) (map[string]bool, error) {
	names := map[string]bool{}
	for _, source := range sources {
		if source.Content == nil {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), source.Path, source.Content, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if name, isName := node.(*ast.Ident); isName {
				names[name.Name] = true
			}
			return true
		})
	}
	return names, nil
}

func generateStorage(command *cobra.Command, request storageRequest, options engine.Options) error {
	adapter, isKnown := storageAdapters[request.adapter]
	if !isKnown && request.adapter != diskAdapter {
		return fmt.Errorf("unknown adapter %q: choose %s, %s", request.adapter, diskAdapter, strings.Join(slices.Sorted(maps.Keys(storageAdapters)), " or "))
	}
	found, err := project.Find(".")
	if err != nil {
		return err
	}
	if err := found.CheckStorageVersion(request.version); err != nil {
		return err
	}
	plan, err := planStorage(found, request.skipTests)
	if err != nil {
		return err
	}
	isAdding := isKnown && !plan.hasOwnStorage
	if isAdding {
		if err := plan.addAdapter(found, request.adapter, adapter); err != nil {
			return err
		}
	}
	report, err := writeGenerated(command, found.Root, plan.files, options)
	if err != nil {
		return err
	}
	printReport(command, report, options.DryRun)
	plan.explain(command, found.Root)
	if isKnown && plan.hasOwnStorage {
		printLine(command, "\nThe server sets its own Storage, so "+request.adapter+" wasn't added. To use it, create it there:\n  "+strings.TrimPrefix(adapter.body, "return "))
	}
	if !isAdding {
		return nil
	}
	adapter.explain(command, found, request.adapter)
	if options.DryRun {
		return nil
	}
	if err := runnerFor(command, found.Root).Run(command.Context(), "go", "mod", "tidy"); err != nil {
		return fmt.Errorf("the files were written, but the project doesn't have the library of %s yet: run go mod tidy: %w", request.adapter, err)
	}
	return nil
}

func (plan *storagePlan) addAdapter(found project.Project, name string, adapter storageAdapter) error {
	addCase := func(content []byte) ([]byte, error) {
		return wiring.AddCase(content, "openStorage", name, adapter.body, "context", adapter.source)
	}
	explanation := "In openStorage in cmd/server, import " + adapter.source + " and add this case:\n  case \"" + name + "\":\n    " + adapter.body
	if err := plan.editOrExplain(found.Root, "cmd/server", addCase, explanation); err != nil {
		return err
	}
	return plan.addLines(found.Root, exampleSettings, adapter.settings)
}

func (adapter storageAdapter) explain(command *cobra.Command, found project.Project, name string) {
	printLine(command, "\n"+settingsPlace(found)+" to keep files there:\n  STORAGE="+name+"\n  "+strings.Join(adapter.settings, "\n  ")+"\n\n"+adapter.advice+"\n\nThe bucket has to accept uploads from your pages: "+storageGuide)
}

func (plan *storagePlan) explain(command *cobra.Command, root string) {
	for _, step := range plan.manual {
		printLine(command, "\n"+step)
	}
	if !plan.hasOwnStorage && !isFile(root, localSettings) {
		printLine(command, "\nThe server doesn't start without STORAGE. Set it in the environment:\n  "+diskSetting)
	}
}

func storageForModel(found project.Project, model schema.Model, version string, skipTests bool) (*storagePlan, error) {
	if !model.HasFiles() {
		return nil, nil
	}
	if err := found.CheckStorageVersion(version); err != nil {
		return nil, err
	}
	plan, err := planStorage(found, skipTests)
	return &plan, err
}

func planStorage(found project.Project, skipTests bool) (storagePlan, error) {
	provided, err := providedValue(found.Root, storageDependency)
	if err != nil {
		return storagePlan{}, err
	}
	plan := storagePlan{hasOwnStorage: provided != "" && provided != generatedStorage}
	declare := func(content []byte) ([]byte, error) { return wiring.Declare(content, storageDependency) }
	if err := plan.edit(found.Root, "types", declare); err != nil {
		return storagePlan{}, fmt.Errorf("%w\nGive Deps in types/ this field, then run the command again:\n  Storage storage.Storage\nfrom %q. If the name storage is taken, import it as fibrilstorage and write Storage fibrilstorage.Storage", err, storageDependency.Import)
	}
	if err := plan.connectServer(found, provided); err != nil {
		return storagePlan{}, err
	}
	if err := plan.editOrExplain(found.Root, "routers", wiring.ServeFiles, "In routers/, import "+storageDependency.Import+" and add this after app.Use(conventions.Recover(), ...):\n  app.Use("+servedFiles+")"); err != nil {
		return storagePlan{}, err
	}
	if skipTests {
		return plan, nil
	}
	return plan, plan.addToTests(found, storageDependency.Name, "memory.New()", memoryImport)
}

func (plan *storagePlan) connectServer(found project.Project, provided string) error {
	if plan.hasOwnStorage {
		return nil
	}
	if provided == "" {
		provide := func(content []byte) ([]byte, error) {
			return wiring.Provide(content, storageDependency.Name, generatedStorage)
		}
		if err := plan.editOrExplain(found.Root, "cmd/server", provide, "In cmd/server, set this in types.Deps{...}:\n  Storage: "+generatedStorage+","); err != nil {
			return err
		}
	}
	known, err := declaredIn(found.Root, "cmd/server")
	if err != nil {
		return err
	}
	if !slices.Contains(known, storageFunction) {
		if isFile(found.Root, storageFile) {
			return errors.New(storageFile + " exists but doesn't declare newStorage: rename it first")
		}
		files, err := scaffold.StorageSupport{}.Files()
		if err != nil {
			return err
		}
		plan.files = append(plan.files, files...)
	}
	for _, name := range []string{exampleSettings, localSettings} {
		if err := plan.addLines(found.Root, name, []string{diskSetting}); err != nil {
			return err
		}
	}
	return plan.ignoreFiles(found.Root)
}

func (plan *storagePlan) ignoreFiles(root string) error {
	current, err := readProjectFile(root, ".gitignore")
	if err != nil || slices.Contains(strings.Fields(string(current)), diskFolder) {
		return err
	}
	content := string(current)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	plan.replace(models.File{Path: ".gitignore", Content: []byte(content + diskFolder + "\n"), Update: current != nil})
	return nil
}
