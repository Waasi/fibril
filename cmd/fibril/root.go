package main

import (
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/toolchain"
)

func newRootCommand() *cobra.Command {
	options := &engine.Options{}
	root := &cobra.Command{
		Use:           "fibril",
		Short:         "Create Fiber projects and generate their code",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().BoolVar(&options.DryRun, "dry-run", false, "show what would change without writing")
	root.PersistentFlags().BoolVar(&options.Force, "force", false, "overwrite existing files and skip confirmations")
	root.AddCommand(
		newNewCommand(options),
		newGenerateCommand(options),
		newDestroyCommand(options),
		newServerCommand(),
		newMigrateCommand(options),
		newRollbackCommand(options),
		newStatusCommand(options),
		newCleanStorageCommand(options),
		newRoutesCommand(),
		newLintCommand(),
		newDoctorCommand(),
		newVersionCommand(),
	)
	return root
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the fibril version",
		Args:  cobra.NoArgs,
		Run:   func(command *cobra.Command, _ []string) { printLine(command, currentVersion()) },
	}
}

func currentVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func runnerFor(command *cobra.Command, dir string) toolchain.Runner {
	return toolchain.Runner{
		Dir:    dir,
		Stdin:  command.InOrStdin(),
		Stdout: command.OutOrStdout(),
		Stderr: command.ErrOrStderr(),
	}
}
