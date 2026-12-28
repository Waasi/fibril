package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
)

func newLintCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "lint",
		Short: "Run the project's lint checks",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			found, err := project.Find(".")
			if err != nil {
				return err
			}
			return alreadyReported(runnerFor(command, found.Root).Run(command.Context(), "make", "--no-print-directory", "lint"))
		},
	}
}

func newDoctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that the tools fibril needs are installed",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			requirements, err := findRequirements()
			if err != nil {
				return err
			}
			return printChecks(command, toolchain.Diagnose(command.Context(), requirements))
		},
	}
}

func findRequirements() (toolchain.Requirements, error) {
	found, err := project.Find(".")
	if errors.Is(err, project.ErrNoProject) {
		return toolchain.Requirements{}, nil
	}
	if err != nil {
		return toolchain.Requirements{}, err
	}
	requirements := toolchain.Requirements{
		Root:      found.Root,
		GoVersion: found.GoVersion,
		Templ:     slices.Contains(found.Config.Formats, models.HTML),
		Tools:     found.Tools,
	}
	if found.Config.Database == models.Mongo {
		requirements.Database = reachDatabase
		requirements.Compose = isFile(found.Root, "compose.yaml")
	}
	return requirements, nil
}

func reachDatabase(ctx context.Context) error {
	database, err := mongo.Connect(ctx)
	if err != nil {
		return err
	}
	return database.Close(ctx)
}

func printChecks(command *cobra.Command, checks []toolchain.Check) error {
	problems := 0
	for _, check := range checks {
		status := "ok"
		if check.Fix != "" {
			status = "missing"
			problems++
		}
		printLine(command, fmt.Sprintf("%-8s %-14s %s", status, check.Name, check.Detail))
		if check.Fix != "" {
			printLine(command, "         fix: "+check.Fix)
		}
	}
	if problems > 0 {
		return fmt.Errorf("%d of %d checks failed", problems, len(checks))
	}
	return nil
}
