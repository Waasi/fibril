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
		checks = append(checks, checkFiber(requirements.Tools))
	}
	if requirements.Database != nil {
		checks = append(checks, checkDatabase(ctx, requirements.Database))
	}
	return checks
}

func checkDatabase(ctx context.Context, connect func(context.Context) error) Check {
	err := connect(ctx)
	switch {
	case err == nil:
		return Check{Name: "mongodb", Detail: "answers"}
	case Has("docker"):
		return Check{Name: "mongodb", Detail: err.Error() + ". If it isn't running, start it with docker compose up -d --wait"}
	}
	return Check{Name: "mongodb", Detail: err.Error(), Fix: dockerInstall}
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
	if !slices.Contains(tools, TemplTool) {
		return Check{Name: "templ", Detail: "not a tool in go.mod", Fix: templInstall}
	}
	return Check{Name: "templ", Detail: "tool in go.mod"}
}
