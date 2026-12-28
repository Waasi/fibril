package lintertest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/txtar"
)

func Run(t *testing.T, analyzer *analysis.Analyzer, changes map[string]string) {
	t.Helper()
	root := t.TempDir()
	for _, file := range txtar.Parse(sample).Files {
		write(t, root, file.Name, string(file.Data))
	}
	for path, content := range changes {
		write(t, root, path, content)
	}
	analysistest.Run(t, root, analyzer, "./...")
}

func write(t *testing.T, root, path, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(strings.TrimLeft(content, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}
