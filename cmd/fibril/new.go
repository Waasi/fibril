package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/mod/module"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
)

type newOptions struct {
	*engine.Options
	module   string
	formats  []string
	database string
	compose  bool
	source   string
}

func newNewCommand(shared *engine.Options) *cobra.Command {
	options := newOptions{Options: shared}
	command := &cobra.Command{
		Use:     "new <name>",
		Short:   "Create a ready-to-run Fiber project",
		Example: "  fibril new demo\n  fibril new api --module github.com/acme/api --formats json\n  fibril new shop --db mongo",
		Args:    cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			return createProject(command, args[0], options)
		},
	}
	command.Flags().StringVar(&options.module, "module", "", "Go module path (default: the project name)")
	command.Flags().StringSliceVar(&options.formats, "formats", []string{"html", "json"}, "view formats: html, json, xml")
	command.Flags().StringVar(&options.database, "db", "none", "database: mongo or none")
	command.Flags().BoolVar(&options.compose, "compose", false, "with --db mongo, add a compose.yaml that runs MongoDB in Docker")
	command.Flags().StringVar(&options.source, "fibril-source", "", "use a local fibril checkout instead of a released version")
	return command
}

func createProject(command *cobra.Command, folder string, options newOptions) error {
	blueprint, err := describeProject(folder, options)
	if err != nil {
		return err
	}
	if err := requireEmpty(folder, options.Force); err != nil {
		return err
	}
	files, err := blueprint.Files()
	if err != nil {
		return err
	}
	config, err := project.ConfigFile(models.Config{Formats: blueprint.Formats, Database: blueprint.Database})
	if err != nil {
		return err
	}
	files = append(files, config)
	report, err := engine.Write(folder, files, *options.Options)
	if err != nil {
		return err
	}
	if !options.DryRun {
		if err := finishProject(command, folder, blueprint, files, report); err != nil {
			return err
		}
	}
	report.Created = append(report.Created, roots.Paths("handlers", "middlewares", "routers")...)
	report.Created = append(report.Created, roots.DatabasePaths(blueprint.Database)...)
	report.Created = append(report.Created, lockfile.Filename)
	printReport(command, report, options.DryRun)
	if !options.DryRun {
		printLine(command, "\nNext steps:\n  "+strings.Join(nextSteps(folder, blueprint), "\n  "))
	}
	return nil
}

func nextSteps(folder string, blueprint scaffold.Project) []string {
	steps := []string{"cd " + folder}
	switch {
	case blueprint.Compose:
		steps = append(steps, "docker compose up -d --wait", "fibril db:migrate")
	case blueprint.Database == models.Mongo:
		steps = append(steps, "set MONGO_URI in .env to your MongoDB, local or hosted", "fibril db:migrate")
	}
	return append(steps, "fibril server")
}

func describeProject(folder string, options newOptions) (scaffold.Project, error) {
	name := filepath.Base(filepath.Clean(folder))
	path := options.module
	if path == "" {
		path = strings.ToLower(name)
	}
	if err := module.CheckImportPath(path); err != nil {
		return scaffold.Project{}, fmt.Errorf("pass a valid module path with --module: %w", err)
	}
	formats, err := models.ParseFormats(options.formats)
	if err != nil {
		return scaffold.Project{}, err
	}
	database, err := models.ParseDatabase(options.database)
	if err != nil {
		return scaffold.Project{}, err
	}
	if options.compose && database != models.Mongo {
		return scaffold.Project{}, errors.New("--compose adds a file that runs MongoDB: pass --db mongo too")
	}
	described := scaffold.Project{Name: name, Module: path, Formats: formats, Database: database, Compose: options.compose, FibrilVersion: currentVersion()}
	if options.source != "" {
		described.FibrilVersion = "v0.0.0"
		described.FibrilSource, err = filepath.Abs(options.source)
		return described, err
	}
	if strings.HasSuffix(described.FibrilVersion, "+dirty") || !strings.HasPrefix(described.FibrilVersion, "v") {
		return scaffold.Project{}, errors.New("this fibril was built from local changes: pass --fibril-source <path to the fibril checkout>")
	}
	return described, nil
}

func requireEmpty(folder string, force bool) error {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 && !force {
		return fmt.Errorf("%s is not empty: choose another name, or pass --force to overwrite its files", folder)
	}
	return nil
}

func finishProject(command *cobra.Command, folder string, blueprint scaffold.Project, files []models.File, report models.Report) error {
	if err := recordFiles(folder, files, report); err != nil {
		return err
	}
	rootFiles, err := roots.Files(folder, blueprint.Module, blueprint.Database)
	if err != nil {
		return err
	}
	if _, err := engine.Write(folder, rootFiles, engine.Options{}); err != nil {
		return err
	}
	return prepareProject(command.Context(), runnerFor(command, folder))
}

func prepareProject(ctx context.Context, runner toolchain.Runner) error {
	steps := [][]string{
		{"go", "mod", "tidy"},
		{"go", "generate", "./..."},
		{"git", "init", "--quiet", "--initial-branch=main"},
	}
	runner.Stdout = runner.Stderr
	for _, step := range steps {
		if err := runner.Run(ctx, step[0], step[1:]...); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(step, " "), err)
		}
	}
	return nil
}

func recordFiles(root string, files []models.File, report models.Report) error {
	lock, err := lockfile.Read(root)
	if err != nil {
		return err
	}
	lock.Record(files, append(report.Created, report.Overwritten...))
	return lock.Save(root)
}
