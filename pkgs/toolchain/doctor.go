package toolchain

import (
	"context"
	"go/version"
	"slices"
	"strings"
)

func Diagnose(ctx context.Context, requirements Requirements) []Check {
	checks := []Check{
		checkGo(ctx, requirements),
		checkLinter(ctx, requirements.Root),
	}
	if requirements.Templ {
		checks = append(checks, checkTempl(requirements.Tools))
	}
	if requirements.Root != "" {
		checks = append(checks, checkFiber(requirements.Tools), checkHooks(ctx, requirements.Root))
	}
	return checks
}

func checkGo(ctx context.Context, requirements Requirements) Check {
	installed := output(ctx, requirements.Root, "go", "env", "GOVERSION")
	wanted := "go" + requirements.GoVersion
	switch {
	case installed == "":
		return Check{Name: "go", Detail: "not installed", Fix: goInstall}
	case requirements.GoVersion != "" && version.Compare(installed, wanted) < 0:
		return Check{Name: "go", Detail: installed + " is older than " + wanted, Fix: goInstall}
	}
	return Check{Name: "go", Detail: installed}
}

func checkLinter(ctx context.Context, dir string) Check {
	if !Has("golangci-lint") {
		return Check{Name: "golangci-lint", Detail: "not installed", Fix: linterInstall}
	}
	installed := strings.TrimPrefix(output(ctx, dir, "golangci-lint", "version", "--short"), "v")
	if !strings.HasPrefix(installed, "2.") {
		return Check{Name: "golangci-lint", Detail: "version 2 is needed, found " + installed, Fix: linterInstall}
	}
	return Check{Name: "golangci-lint", Detail: installed}
}

func checkFiber(tools []string) Check {
	switch {
	case slices.Contains(tools, FiberTool):
		return Check{Name: "fiber", Detail: "tool in go.mod"}
	case Has("fiber"):
		return Check{Name: "fiber", Detail: "installed"}
	}
	return Check{Name: "fiber", Detail: "not a tool in go.mod", Fix: FiberInstall}
}

func checkTempl(tools []string) Check {
	if !slices.Contains(tools, templTool) {
		return Check{Name: "templ", Detail: "not a tool in go.mod", Fix: templInstall}
	}
	return Check{Name: "templ", Detail: "tool in go.mod"}
}

func checkHooks(ctx context.Context, root string) Check {
	if output(ctx, root, "git", "config", "core.hooksPath") != hooksPath {
		return Check{Name: "git hooks", Detail: "not set", Fix: hooksInstall}
	}
	return Check{Name: "git hooks", Detail: "set"}
}
