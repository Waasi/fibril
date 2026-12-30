package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/models"
)

type handlerOptions struct {
	*engine.Options
	version    string
	formats    []string
	route      string
	skipViews  bool
	skipRoutes bool
	skipTests  bool
}

func newGenerateCommand(shared *engine.Options) *cobra.Command {
	group := &cobra.Command{
		Use:                "generate",
		Aliases:            []string{"g"},
		Short:              "Generate code",
		PersistentPostRunE: func(command *cobra.Command, _ []string) error { return addInstructions(command, shared.DryRun) },
	}
	options := handlerOptions{Options: shared, version: currentVersion()}
	handler := &cobra.Command{
		Use:     "handler <resource> <action>...",
		Short:   "Generate a resource's handler, views and routes, or add actions to it",
		Example: "  fibril g handler user list_users get_user create_user\n  fibril g handler user search --route \"GET /users/search\"",
		Args:    cobra.MinimumNArgs(2),
		RunE: func(command *cobra.Command, args []string) error {
			return generateHandler(command, args[0], args[1:], options)
		},
	}
	handler.Flags().StringSliceVar(&options.formats, "formats", nil, "view formats: html, json, xml (default: the project's formats)")
	handler.Flags().StringVar(&options.route, "route", "", "route of a single action, such as \"GET /users/search\"")
	handler.Flags().BoolVar(&options.skipViews, "skip-views", false, "don't create views")
	handler.Flags().BoolVar(&options.skipRoutes, "skip-routes", false, "don't create a router")
	handler.Flags().BoolVar(&options.skipTests, "skip-tests", false, skipTestsHelp)
	group.AddCommand(handler, newGenerateModelCommand(shared), newGenerateResourceCommand(shared), newGenerateMigrationCommand(shared), newGenerateMailerCommand(shared), newGenerateStorageCommand(shared), newGenerateAuthCommand(shared))
	return group
}

func generateHandler(command *cobra.Command, name string, actions []string, options handlerOptions) error {
	found, err := project.Find(".")
	if err != nil {
		return err
	}
	if err := found.CheckAccessVersion(options.version); err != nil {
		return err
	}
	request, err := describeRequest(found, name, actions, options)
	if err != nil {
		return err
	}
	plan, err := request.Plan()
	if err != nil {
		return err
	}
	files, err := withSupport(found, plan.Files, options.skipTests)
	if err != nil {
		return err
	}
	report, err := writeGenerated(command, found.Root, files, *options.Options)
	if err != nil {
		return err
	}
	report.Updated = append(report.Updated, changedRoots(plan.Files, report.Created)...)
	printReport(command, report, options.DryRun)
	printRouteLines(command, plan)
	return printAppHint(command, found, report)
}

func writeGenerated(command *cobra.Command, root string, files []models.File, options engine.Options) (models.Report, error) {
	lock, err := lockfile.Read(root)
	if err != nil {
		return models.Report{}, err
	}
	pristine := pristineUpdates(root, files, lock)
	report, err := engine.Write(root, files, options)
	if err != nil || options.DryRun {
		return report, err
	}
	lock.Record(files, append(append(pristine, report.Created...), report.Overwritten...))
	if err := lock.Save(root); err != nil {
		return report, err
	}
	return report, regenerate(command, root)
}

func describeRequest(found project.Project, name string, actionNames []string, options handlerOptions) (resource.Request, error) {
	parsed, err := found.ParseResource(name)
	if err != nil {
		return resource.Request{}, err
	}
	request := resource.Request{
		Root:       found.Root,
		Module:     found.Module,
		Resource:   parsed,
		Formats:    found.Config.Formats,
		SkipRoutes: options.skipRoutes,
		Overwrite:  options.Force,
	}
	if request.RequiresUser, err = signsIn(found.Root, options.skipTests); err != nil {
		return resource.Request{}, err
	}
	for _, actionName := range actionNames {
		action, err := models.ParseAction(parsed, actionName)
		if err != nil {
			return resource.Request{}, err
		}
		request.Actions = append(request.Actions, action)
	}
	if options.route != "" {
		route, err := models.ParseRoute(options.route)
		if err != nil {
			return resource.Request{}, err
		}
		request.Route = &route
	}
	if options.skipViews {
		request.Formats = nil
	} else if len(options.formats) > 0 {
		if request.Formats, err = models.ParseFormats(options.formats); err != nil {
			return resource.Request{}, err
		}
	}
	if request.RequiresUser && !options.skipTests {
		return request, checkSignInPage(found, request.Formats)
	}
	return request, nil
}

func pristineUpdates(root string, files []models.File, lock lockfile.Lock) []string {
	var paths []string
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
		if err == nil && file.Update && lock.IsPristine(file.Path, content) {
			paths = append(paths, file.Path)
		}
	}
	return paths
}

func changedRoots(files []models.File, created []string) []string {
	isCreated := map[string]bool{}
	for _, path := range created {
		isCreated[path] = true
	}
	var folders []string
	for _, file := range files {
		parent := filepath.ToSlash(filepath.Dir(filepath.Dir(file.Path)))
		if isCreated[file.Path] && (parent == "handlers" || parent == "routers") && filepath.Base(file.Path) == "types.go" {
			folders = append(folders, parent)
		}
	}
	return roots.Paths(folders...)
}

func regenerate(command *cobra.Command, root string) error {
	runner := runnerFor(command, root)
	runner.Stdout = runner.Stderr
	if err := runner.Run(command.Context(), "go", "generate", "./..."); err != nil {
		return fmt.Errorf("go generate ./...: %w", err)
	}
	return nil
}

func printRouteLines(command *cobra.Command, plan resource.Plan) {
	if len(plan.Unlisted) > 0 {
		printLine(command, "\nAdd to conventions.Negotiate in "+plan.RoutesFile+": "+strings.Join(plan.Unlisted, ", "))
	}
	if len(plan.RouteLines) == 0 {
		return
	}
	printLine(command, "\nAdd to "+plan.RoutesFile+":")
	for _, line := range plan.RouteLines {
		printLine(command, "  "+line)
	}
}
