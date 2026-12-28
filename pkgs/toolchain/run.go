package toolchain

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

func Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (runner Runner) Run(ctx context.Context, name string, args ...string) error {
	return runner.command(ctx, name, args...).Run()
}

func (runner Runner) RunForwardingSignals(ctx context.Context, name string, args ...string) error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	command := runner.command(ctx, name, args...)
	if err := command.Start(); err != nil {
		return err
	}
	finished := make(chan error, 1)
	go func() { finished <- command.Wait() }()
	for {
		select {
		case err := <-finished:
			return err
		case received := <-signals:
			_ = command.Process.Signal(received)
		}
	}
}

func (runner Runner) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = runner.Dir
	command.Env = append(os.Environ(), runner.Environment...)
	command.Stdin = runner.Stdin
	command.Stdout = runner.Stdout
	command.Stderr = runner.Stderr
	return command
}

func output(ctx context.Context, dir, name string, args ...string) string {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = dir
	content, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}
