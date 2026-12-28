package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

func newGenerateMigrationCommand(shared *engine.Options) *cobra.Command {
	return &cobra.Command{
		Use:     "migration <name>",
		Short:   "Generate a migration with Up and Down",
		Example: "  fibril g migration add_currency_to_invoices",
		Args:    cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			return generateMigration(command, args[0], *shared)
		},
	}
}

func newMigrateCommand(options *engine.Options) *cobra.Command {
	return newDatabaseCommand(options, "db:migrate", "Apply pending migrations and create missing indexes", cobra.NoArgs, func([]string) []string {
		return []string{"up"}
	})
}

func newRollbackCommand(options *engine.Options) *cobra.Command {
	return newDatabaseCommand(options, "db:rollback [steps]", "Undo the last migration, or the last few", validSteps, func(args []string) []string {
		return append([]string{"down"}, args...)
	})
}

func newStatusCommand(options *engine.Options) *cobra.Command {
	return newDatabaseCommand(options, "db:status", "List applied and pending migrations", cobra.NoArgs, func([]string) []string {
		return []string{"status"}
	})
}

func newDatabaseCommand(options *engine.Options, use, short string, args cobra.PositionalArgs, arguments func(args []string) []string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  args,
		RunE: func(command *cobra.Command, args []string) error {
			found, err := project.FindWithDatabase(".")
			if err != nil {
				return err
			}
			run := append([]string{"run", "./cmd/migrate"}, arguments(args)...)
			if options.DryRun {
				run = append(run, "--dry-run")
			}
			return alreadyReported(runnerFor(command, found.Root).Run(command.Context(), "go", run...))
		},
	}
}

func generateMigration(command *cobra.Command, name string, options engine.Options) error {
	found, err := project.FindWithDatabase(".")
	if err != nil {
		return err
	}
	existing, err := roots.Migrations(found.Root)
	if err != nil {
		return err
	}
	migration, err := models.ParseMigration(name, existing, time.Now())
	if err != nil {
		return err
	}
	files, err := scaffold.Migration{Migration: migration}.Files()
	if err != nil {
		return err
	}
	report, err := writeGenerated(command, found.Root, files, options)
	if err != nil {
		return err
	}
	report.Updated = append(report.Updated, "pkgs/db/migrations/all.go")
	printReport(command, report, options.DryRun)
	return nil
}

func validSteps(command *cobra.Command, args []string) error {
	if err := cobra.MaximumNArgs(1)(command, args); err != nil || len(args) == 0 {
		return err
	}
	if steps, err := strconv.Atoi(args[0]); err != nil || steps < 1 {
		return fmt.Errorf("%q is not a number of migrations to undo", args[0])
	}
	return nil
}
