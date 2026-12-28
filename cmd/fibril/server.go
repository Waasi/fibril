package main

import (
	"errors"
	"slices"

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
			fiber, err := fiberCommand(found.Tools)
			if err != nil {
				return err
			}
			arguments := append(fiber[1:], "dev",
				"--target", "./cmd/server",
				"--extensions", "go,templ",
				"--pre-run", "go generate ./...",
			)
			return runnerFor(command, found.Root).RunForwardingSignals(command.Context(), fiber[0], arguments...)
		},
	}
}

func fiberCommand(tools []string) ([]string, error) {
	switch {
	case slices.Contains(tools, toolchain.FiberTool):
		return []string{"go", "tool", toolchain.FiberTool}, nil
	case toolchain.Has("fiber"):
		return []string{"fiber"}, nil
	}
	return nil, errors.New("this project doesn't have the Fiber CLI: run " + toolchain.FiberInstall)
}
