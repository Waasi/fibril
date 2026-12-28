package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/toolchain"
)

func newServerCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "server",
		Aliases: []string{"s"},
		Short:   "Run the app and restart it when files change",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			found, err := project.Find(".")
			if err != nil {
				return err
			}
			if !toolchain.Has("fiber") {
				return errors.New("the fiber CLI is not installed: run " + toolchain.FiberInstall)
			}
			return runnerFor(command, found.Root).RunForwardingSignals(command.Context(), "fiber", "dev",
				"--target", "./cmd/server",
				"--extensions", "go,templ",
				"--pre-run", "go generate ./...",
			)
		},
	}
}
