package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func execute(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	command := newRootCommand()
	command.SetArgs(args)
	command.SetIn(strings.NewReader(input))
	command.SetOut(&output)
	command.SetErr(&output)
	err := command.ExecuteContext(t.Context())
	return output.String(), err
}

func seedProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, content := range map[string]string{
		"fibril.json":           `{"formats": ["json"]}`,
		"go.mod":                "module demo\n\ngo 1.27.5\n",
		"Makefile":              "lint:\n\t@exit 7\n",
		"handlers/user/user.go": "package user\n",
	} {
		target := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(filepath.Join(root, "handlers"))
	return root
}

func TestHelpListsEveryCommand(t *testing.T) {
	output, err := execute(t, "", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"new", "generate", "destroy", "server", "routes", "lint", "verify", "doctor", "version", "--dry-run", "--force"} {
		if !strings.Contains(output, name) {
			t.Errorf("help misses %s", name)
		}
	}
}

func TestProjectCommandsExplainMissingProject(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"g", "handler", "user", "show"}, {"d", "handler", "user"}, {"s"}, {"routes"}, {"lint"}, {"verify"}} {
		if _, err := execute(t, "", args...); err == nil || !strings.Contains(err.Error(), "fibril new") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}

func TestNewRefusesUsedFoldersAndDryRunWritesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	output, err := execute(t, "", "new", "demo", "--dry-run", "--fibril-source", ".")
	if err != nil || !strings.Contains(output, "handlers/health/get_health.go") {
		t.Errorf("dry run: %v\n%s", err, output)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Errorf("dry run wrote %v", entries)
	}
	if err := os.WriteFile("notes.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := execute(t, "", "new", ".", "--module", "demo", "--fibril-source", "."); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("used folder: %v", err)
	}
}

func TestDestroyAsksFirst(t *testing.T) {
	root := seedProject(t)
	for _, input := range []string{"", "n\n"} {
		output, err := execute(t, input, "d", "handler", "user")
		if err == nil || !strings.Contains(output, "Warning: 1 of these files") {
			t.Errorf("%q: %v\n%s", input, err, output)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "handlers/user/user.go")); err != nil {
		t.Error(err)
	}
	if output, err := execute(t, "y\n", "d", "handler", "user"); err != nil {
		t.Errorf("%v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(root, "handlers/user")); !os.IsNotExist(err) {
		t.Errorf("still there: %v", err)
	}
}

func TestLintPassesTheExitCodeThrough(t *testing.T) {
	seedProject(t)
	if code := run(t.Context(), []string{"lint"}); code != 2 {
		t.Errorf("got exit code %d, want make's 2", code)
	}
}

func TestServerExplainsMissingFiber(t *testing.T) {
	seedProject(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := execute(t, "", "server"); err == nil || !strings.Contains(err.Error(), "go get -tool github.com/gofiber/cli/fiber@latest") {
		t.Errorf("got %v", err)
	}
}
