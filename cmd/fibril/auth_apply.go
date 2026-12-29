package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/models"
)

type savedFiles map[string][]byte

func (plan *authPlan) switchProvider(command *cobra.Command, root string, options engine.Options) (models.Report, error) {
	if options.DryRun {
		return plan.writeSwitch(root, options)
	}
	saved, err := plan.saveFiles(root)
	if err != nil {
		return models.Report{}, err
	}
	started := command.Context()
	untilStopped, stop := signal.NotifyContext(started, os.Interrupt, syscall.SIGTERM)
	defer stop()
	command.SetContext(untilStopped)
	defer command.SetContext(started)
	report, err := plan.writeSwitch(root, options)
	if plan.skipsCheck {
		if err == nil {
			err = regenerate(command, root)
		}
		if err != nil {
			printReport(command, report, false)
			plan.explainSwitch(command)
		}
		return report, err
	}
	if err == nil {
		err = plan.compile(command, root)
	}
	if err == nil {
		return report, nil
	}
	if restoreErr := saved.restore(root); restoreErr != nil {
		return report, errors.Join(err, fmt.Errorf("some files could not be put back, get them from git: %w", restoreErr))
	}
	failure := undone(untilStopped, plan.provider, err)
	command.SetContext(context.WithoutCancel(started))
	if err := regenerate(command, root); err != nil {
		return report, errors.Join(failure, fmt.Errorf("go generate ./... fails without the switch too. Fix what it reports above and run it again: %w", err))
	}
	return report, failure
}

func undone(ctx context.Context, provider string, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("the switch to %s was stopped, so every file is back as it was. Run the command again to switch: %w", provider, ctx.Err())
	}
	return fmt.Errorf("every file is back as it was, because the switch to %s failed: %w", provider, err)
}

func (plan *authPlan) compile(command *cobra.Command, root string) error {
	if err := regenerate(command, root); err != nil {
		return err
	}
	if compiled := plan.compiled(); compiled != "" && !isFile(root, compiled) {
		return errors.New("the pages were not compiled: add\n  " + templDirective + "\nto cmd/server/generate.go, below the other line, then run the command again")
	}
	if err := runnerFor(command, root).Run(command.Context(), "go", "mod", "tidy"); err != nil {
		return fmt.Errorf("go mod tidy: %w", err)
	}
	if err := runnerFor(command, root).Run(command.Context(), "go", "vet", onlyCompile, "./..."); err != nil {
		return fmt.Errorf("the project wouldn't compile with it. Remove what go vet lists above, such as uses of the old sign-in, then run the command again. To switch first and fix your code afterwards, pass --skip-check: %w", err)
	}
	return nil
}

func (plan *authPlan) writeSwitch(root string, options engine.Options) (models.Report, error) {
	lock, err := lockfile.Read(root)
	if err != nil {
		return models.Report{}, err
	}
	generated := append(pristineUpdates(root, plan.files, lock), plan.outdated...)
	isLast := func(file models.File) bool { return file.Path == signInTypesFile }
	report, err := engine.Write(root, slices.DeleteFunc(slices.Clone(plan.files), isLast), options)
	if err != nil {
		return report, err
	}
	report.Deleted = plan.change.removed
	if !options.DryRun {
		if err := deleteFiles(root, plan.change.removed); err != nil {
			return report, err
		}
	}
	types, err := engine.Write(root, slices.DeleteFunc(slices.Clone(plan.files), func(file models.File) bool { return !isLast(file) }), options)
	report.Created, report.Updated = append(report.Created, types.Created...), append(report.Updated, types.Updated...)
	if err != nil || options.DryRun {
		return report, err
	}
	lock.Forget(plan.change.removed)
	lock.Record(plan.files, append(generated, report.Created...))
	return report, lock.Save(root)
}

func (plan *authPlan) saveFiles(root string) (savedFiles, error) {
	names := slices.Concat(plan.change.removed, []string{"go.mod", "go.sum", lockfile.Filename})
	for _, file := range plan.files {
		names = append(names, file.Path)
		if page, isPage := strings.CutSuffix(file.Path, ".templ"); isPage {
			names = append(names, page+"_templ.go")
		}
	}
	saved := savedFiles{}
	for _, name := range names {
		content, err := readProjectFile(root, name)
		if err != nil {
			return nil, err
		}
		saved[name] = content
	}
	return saved, nil
}

func (saved savedFiles) restore(root string) error {
	var problems []error
	for name, content := range saved {
		target := filepath.Join(root, filepath.FromSlash(name))
		if content != nil {
			problems = append(problems, os.MkdirAll(filepath.Dir(target), 0o755), os.WriteFile(target, content, 0o644))
			continue
		}
		if isFile(root, name) {
			problems = append(problems, deleteFiles(root, []string{name}))
		}
	}
	return errors.Join(problems...)
}

func deleteFiles(root string, names []string) error {
	for _, name := range names {
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.Remove(target); err != nil {
			return err
		}
		folder := filepath.Dir(target)
		entries, err := os.ReadDir(folder)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			if err := os.Remove(folder); err != nil {
				return err
			}
		}
	}
	return nil
}
