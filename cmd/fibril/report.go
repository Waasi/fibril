package main

import (
	"fmt"

	"github.com/spf13/cobra"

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

func printLine(command *cobra.Command, line string) {
	_, _ = fmt.Fprintln(command.OutOrStdout(), line)
}
