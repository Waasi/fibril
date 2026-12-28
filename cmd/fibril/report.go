package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/models"
)

func printReport(command *cobra.Command, report models.Report, dryRun bool) {
	groups := []struct {
		label string
		paths []string
	}{
		{"create", report.Created},
		{"update", report.Updated},
		{"overwrite", report.Overwritten},
		{"skip", report.Skipped},
		{"delete", report.Deleted},
	}
	for _, group := range groups {
		for _, path := range group.paths {
			printLine(command, fmt.Sprintf("%11s  %s", group.label, path))
		}
	}
	summary := fmt.Sprintf("\n%d created, %d updated, %d overwritten, %d skipped",
		len(report.Created), len(report.Updated), len(report.Overwritten), len(report.Skipped))
	if len(report.Deleted) > 0 {
		summary += fmt.Sprintf(", %d deleted", len(report.Deleted))
	}
	printLine(command, summary)
	if dryRun {
		printLine(command, "Dry run: nothing was written.")
	}
}

func printAppHint(command *cobra.Command, found project.Project, report models.Report) error {
	app, err := readProjectFile(found.Root, "routers/app.go")
	if err != nil {
		return err
	}
	formats := errorPageFormats(found)
	if lines := unofferedErrorPages(app, formats); len(lines) > 0 && bytes.Equal(offerErrorPages(app, formats), app) {
		printLine(command, "\nAdd to the error pages in routers/app.go:\n"+strings.Join(lines, "\n"))
	}
	if !slices.Contains(report.Created, "routers/app.go") {
		return nil
	}
	server, err := readProjectFile(found.Root, "cmd/server/main.go")
	if err != nil || server == nil || bytes.Contains(server, []byte("routers.NewApp(")) {
		return err
	}
	printLine(command, "\nrouters/app.go now builds the app, with its error pages and notices. Use it in cmd/server/main.go, in place of fiber.New and the lines that register routes:\n  app := routers.NewApp(deps)")
	return nil
}

func printLine(command *cobra.Command, line string) {
	_, _ = fmt.Fprintln(command.OutOrStdout(), line)
}
