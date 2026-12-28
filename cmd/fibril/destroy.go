package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/models"
)

func newDestroyCommand(options *engine.Options) *cobra.Command {
	group := &cobra.Command{Use: "destroy", Aliases: []string{"d"}, Short: "Remove generated code"}
	group.AddCommand(newDestroyModelCommand(options), newDestroyResourceCommand(options), &cobra.Command{
		Use:   "handler <resource>",
		Short: "Remove a resource's handler, views and routes",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			return destroyHandler(command, args[0], *options)
		},
	})
	return group
}

func destroyHandler(command *cobra.Command, name string, options engine.Options) error {
	found, err := project.Find(".")
	if err != nil {
		return err
	}
	parsed, err := models.ParseResource(name)
	if err != nil {
		return err
	}
	return destroyFiles(command, found.Root, parsed.Name(), resource.Paths(parsed), options)
}

func destroyFiles(command *cobra.Command, root, name string, paths []string, options engine.Options) error {
	lock, err := lockfile.Read(root)
	if err != nil {
		return err
	}
	removal, err := resource.PlanRemoval(root, name, paths, lock)
	if err != nil {
		return err
	}
	printRemoval(command, removal)
	if options.DryRun {
		printLine(command, "\nDry run: nothing was deleted.")
		return nil
	}
	if !options.Force && !confirm(command, len(removal.Files)) {
		return errors.New("cancelled, nothing was deleted")
	}
	if err := removal.Apply(root); err != nil {
		return err
	}
	lock.Forget(removal.Files)
	if err := lock.Save(root); err != nil {
		return err
	}
	return regenerate(command, root)
}

func printRemoval(command *cobra.Command, removal resource.Removal) {
	for _, file := range removal.Files {
		note := ""
		if slices.Contains(removal.Edited, file) {
			note = "  (edited or added after generation)"
		}
		printLine(command, fmt.Sprintf("%11s  %s%s", "delete", file, note))
	}
	if len(removal.Edited) > 0 {
		printLine(command, fmt.Sprintf("\nWarning: %d of these files contain changes that fibril can't regenerate.", len(removal.Edited)))
	}
}

func confirm(command *cobra.Command, count int) bool {
	_, _ = fmt.Fprintf(command.OutOrStdout(), "\nDelete %d files? [y/N] ", count)
	answer, err := bufio.NewReader(command.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
