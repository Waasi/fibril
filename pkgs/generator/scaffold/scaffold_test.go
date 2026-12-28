package scaffold

import (
	"os"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
)

func TestVersionsMatchGoMod(t *testing.T) {
	content, err := os.ReadFile("../../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"github.com/gofiber/fiber/v3 " + FiberVersion, "github.com/gofiber/cli " + FiberCLIVersion, "github.com/a-h/templ " + TemplVersion, "go " + GoVersion} {
		if !strings.Contains(string(content), line+"\n") && !strings.Contains(string(content), line+" //") {
			t.Errorf("go.mod does not have %q: update the constants", line)
		}
	}
}

func TestProjectOnlyHasChosenFormats(t *testing.T) {
	files, err := Project{Name: "api", Module: "api", Formats: []models.Format{models.JSON}, FibrilVersion: "v0.1.0"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file.Path, ".templ") || file.Path == "views/health/xml.go" {
			t.Errorf("unexpected %s", file.Path)
		}
		if strings.Contains(string(file.Content), "a-h/templ") {
			t.Errorf("%s mentions templ", file.Path)
		}
	}
}

func TestProjectsDoNotDependOnWaasiStack(t *testing.T) {
	formats := []models.Format{models.HTML, models.JSON, models.XML}
	files, err := Project{Name: "api", Module: "api", Formats: formats, FibrilVersion: "v0.1.0"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		for _, name := range []string{"waasi-stack", "golint-rules", "make verify", "make setup", ".githooks", "FEATURES.md"} {
			if strings.Contains(string(file.Content), name) || strings.Contains(file.Path, name) {
				t.Errorf("%s mentions %s", file.Path, name)
			}
		}
	}
}
