package toolchain

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDoctorNamesMissingToolsAndFixes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	checks := Diagnose(t.Context(), Requirements{Root: t.TempDir(), GoVersion: "1.27.5", Templ: true})
	wanted := map[string]string{
		"go":            "https://go.dev/dl",
		"golangci-lint": "go install github.com/golangci",
		"fiber":         "go get -tool github.com/gofiber/cli/fiber@latest",
		"templ":         "go get -tool github.com/a-h/templ/cmd/templ",
	}
	if len(checks) != len(wanted) {
		t.Errorf("got %d checks", len(checks))
	}
	for _, check := range checks {
		if !strings.Contains(check.Fix, wanted[check.Name]) || check.Fix == "" {
			t.Errorf("%s: fix is %q", check.Name, check.Fix)
		}
	}
}

func TestDoctorChecksTheDatabase(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	answers := func(context.Context) error { return nil }
	fails := func(context.Context) error { return errors.New("unreachable") }
	if check := checkDatabase(t.Context(), Requirements{Database: answers}); check.Fix != "" || check.Detail != "answers" {
		t.Errorf("up: %+v", check)
	}
	for hasCompose, fix := range map[bool]string{false: setAddress, true: startCompose} {
		check := checkDatabase(t.Context(), Requirements{Database: fails, Compose: hasCompose})
		if check.Fix != fix || check.Detail != "unreachable" || strings.Contains(check.Fix, "docker compose") != hasCompose {
			t.Errorf("down, with a compose file %t: %+v", hasCompose, check)
		}
	}
}

func TestDoctorAcceptsFiberFromGoMod(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if check := checkFiber([]string{FiberTool}); check.Fix != "" {
		t.Errorf("got %+v", check)
	}
}

func TestDoctorFlagsAnOlderGo(t *testing.T) {
	check := checkGo(t.Context(), Requirements{GoVersion: "9.99.0"})
	if check.Fix == "" || !strings.Contains(check.Detail, "older than go9.99.0") {
		t.Errorf("got %+v", check)
	}
}
