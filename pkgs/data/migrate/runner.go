package migrate

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"
)

func (runner Runner[DB]) AfterUp(step Step[DB]) Runner[DB] {
	runner.afterUp = append(slices.Clone(runner.afterUp), step)
	return runner
}

func (runner Runner[DB]) DryRun() Runner[DB] {
	runner.isDryRun = true
	return runner
}

func (runner Runner[DB]) Execute(ctx context.Context, arguments []string) error {
	if index := slices.Index(arguments, dryRunFlag); index >= 0 {
		return runner.DryRun().Execute(ctx, slices.Delete(slices.Clone(arguments), index, index+1))
	}
	command, rest := "", arguments
	if len(rest) > 0 {
		command, rest = rest[0], rest[1:]
	}
	switch {
	case command == "up" && len(rest) == 0:
		count, err := runner.Up(ctx)
		return runner.report(count, "migrated", err)
	case command == "down" && len(rest) <= 1:
		steps, err := parseSteps(rest)
		if err != nil {
			return err
		}
		count, err := runner.Down(ctx, steps)
		return runner.report(count, "rolled back", err)
	case command == "status" && len(rest) == 0:
		return runner.printStatus(ctx)
	}
	return ErrUsage
}

func (runner Runner[DB]) Up(ctx context.Context) (int, error) {
	states, err := runner.Status(ctx)
	if err != nil {
		return 0, err
	}
	isApplied := map[int64]bool{}
	for _, state := range states {
		isApplied[state.Version] = state.Applied
	}
	count := 0
	for _, migration := range runner.migrations {
		if isApplied[migration.Version] {
			continue
		}
		runner.printf("up      %d %s\n", migration.Version, migration.Name)
		if runner.isDryRun {
			count++
			continue
		}
		if err := migration.Up(ctx, runner.database); err != nil {
			return count, fmt.Errorf("%d %s: %w", migration.Version, migration.Name, err)
		}
		applied := Applied{Version: migration.Version, Name: migration.Name, AppliedAt: time.Now().UTC()}
		if err := runner.history.Record(ctx, applied); err != nil {
			return count, fmt.Errorf("record %d %s: %w", migration.Version, migration.Name, err)
		}
		count++
	}
	if runner.isDryRun {
		return count, nil
	}
	for _, step := range runner.afterUp {
		if err := step(ctx, runner.database); err != nil {
			return count, err
		}
	}
	return count, nil
}

func (runner Runner[DB]) Down(ctx context.Context, steps int) (int, error) {
	states, err := runner.Status(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, state := range slices.Backward(states) {
		if count >= steps {
			break
		}
		if !state.Applied {
			continue
		}
		if err := runner.revert(ctx, state); err != nil {
			return count, fmt.Errorf("%d %s: %w", state.Version, state.Name, err)
		}
		count++
	}
	return count, nil
}

func (runner Runner[DB]) Status(ctx context.Context) ([]State, error) {
	applied, err := runner.history.Applied(ctx)
	if err != nil {
		return nil, err
	}
	states := map[int64]State{}
	for _, record := range applied {
		states[record.Version] = State{Version: record.Version, Name: record.Name, Applied: true, MissingCode: true}
	}
	for _, migration := range runner.migrations {
		_, isApplied := states[migration.Version]
		states[migration.Version] = State{Version: migration.Version, Name: migration.Name, Applied: isApplied}
	}
	var sorted []State
	for _, state := range states {
		sorted = append(sorted, state)
	}
	slices.SortFunc(sorted, func(left, right State) int { return cmp.Compare(left.Version, right.Version) })
	return sorted, nil
}

func (runner Runner[DB]) revert(ctx context.Context, state State) error {
	index := slices.IndexFunc(runner.migrations, func(migration Migration[DB]) bool { return migration.Version == state.Version })
	if index < 0 {
		return ErrMissingCode
	}
	migration := runner.migrations[index]
	if migration.Down == nil {
		return ErrIrreversible
	}
	runner.printf("down    %d %s\n", migration.Version, migration.Name)
	if runner.isDryRun {
		return nil
	}
	if err := migration.Down(ctx, runner.database); err != nil {
		return err
	}
	return runner.history.Forget(ctx, migration.Version)
}

func (runner Runner[DB]) report(count int, action string, err error) error {
	switch {
	case err == nil && runner.isDryRun:
		runner.printf("dry run: %d would be %s, nothing was changed\n", count, action)
	case err == nil:
		runner.printf("%d %s\n", count, action)
	}
	return err
}

func (runner Runner[DB]) printStatus(ctx context.Context) error {
	states, err := runner.Status(ctx)
	if err != nil {
		return err
	}
	if len(states) == 0 {
		runner.printf("no migrations yet: create one with fibril g migration <name>\n")
	}
	for _, state := range states {
		label, note := "pending", ""
		if state.Applied {
			label = "applied"
		}
		if state.MissingCode {
			note = "  (its file is gone)"
		}
		runner.printf("%s %d %s%s\n", label, state.Version, state.Name, note)
	}
	return nil
}

func (runner Runner[DB]) printf(format string, arguments ...any) {
	_, _ = fmt.Fprintf(runner.output, format, arguments...)
}

func parseSteps(arguments []string) (int, error) {
	if len(arguments) == 0 {
		return 1, nil
	}
	steps, err := strconv.Atoi(arguments[0])
	if err != nil || steps < 1 {
		return 0, fmt.Errorf("%w: %q is not a number of steps", ErrUsage, arguments[0])
	}
	return steps, nil
}
