package scaffold

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
)

func TestVersionsMatchGoMod(t *testing.T) {
	content, err := os.ReadFile("../../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"github.com/gofiber/fiber/v3 " + FiberVersion, "github.com/gofiber/cli " + FiberCLIVersion, "github.com/a-h/templ " + TemplVersion, "go.mongodb.org/mongo-driver/v2 " + MongoVersion, "go " + GoVersion} {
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
		if strings.HasSuffix(file.Path, ".templ") || strings.HasSuffix(file.Path, "/xml.go") {
			t.Errorf("unexpected %s", file.Path)
		}
		if strings.Contains(string(file.Content), "a-h/templ") {
			t.Errorf("%s mentions templ", file.Path)
		}
		if content := strings.ToLower(string(file.Content)); strings.Contains(content, "mongo") || strings.Contains(content, "models()") {
			t.Errorf("%s mentions a database", file.Path)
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
		for _, name := range []string{"waasi-stack", "golint-rules", "make setup", ".githooks", "FEATURES.md", "Restate the task", "When corrected"} {
			if strings.Contains(string(file.Content), name) || strings.Contains(file.Path, name) {
				t.Errorf("%s mentions %s", file.Path, name)
			}
		}
	}
}

func TestWelcomePageLoadsNothingExternal(t *testing.T) {
	files, err := Project{Name: "api", Module: "api", Formats: []models.Format{models.HTML}, FibrilVersion: "v0.1.0"}.Files()
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(files, func(file models.File) bool { return file.Path == "views/home/html.templ" })
	if index < 0 {
		t.Fatal("the project has no welcome page")
	}
	page := strings.ReplaceAll(string(files[index].Content), `xmlns="http://www.w3.org/2000/svg"`, "")
	for _, reference := range []string{"https://", `="http`, `="//`, "src=", "url(", "@import", "<script"} {
		if strings.Contains(page, reference) {
			t.Errorf("the welcome page contains %s", reference)
		}
	}
}

func TestWelcomePageQuotesTheProjectName(t *testing.T) {
	_, err := Project{Name: `my "best" app`, Module: "api", Formats: []models.Format{models.JSON}, FibrilVersion: "v0.1.0"}.Files()
	if err != nil {
		t.Fatal(err)
	}
}

func TestOnlyComposeProjectsMentionDocker(t *testing.T) {
	for _, hasCompose := range []bool{false, true} {
		files, err := Project{Name: "shop", Module: "shop", Formats: []models.Format{models.HTML}, Database: models.Mongo, Compose: hasCompose, FibrilVersion: "v0.1.0"}.Files()
		if err != nil {
			t.Fatal(err)
		}
		mentions := map[string]bool{}
		for _, file := range files {
			if file.Path == "compose.yaml" || strings.Contains(strings.ToLower(string(file.Content)), "docker") {
				mentions[file.Path] = true
			}
		}
		want := map[string]bool{}
		if hasCompose {
			want = map[string]bool{"compose.yaml": true, "README.md": true, "AGENTS.md": true}
		}
		if !maps.Equal(mentions, want) {
			t.Errorf("with compose %t: %v", hasCompose, mentions)
		}
	}
}

func TestTheGuideOnlyDescribesComponentsThatExist(t *testing.T) {
	for _, format := range []models.Format{models.HTML, models.JSON, models.XML} {
		files, err := Project{Name: "shop", Module: "shop", Formats: []models.Format{format}, Database: models.Mongo, FibrilVersion: "v0.1.0"}.Files()
		if err != nil {
			t.Fatal(err)
		}
		hasComponents, isDescribed := false, false
		for _, file := range files {
			hasComponents = hasComponents || strings.HasPrefix(file.Path, "views/components/")
			isDescribed = isDescribed || file.Path == "AGENTS.md" && strings.Contains(string(file.Content), "views/components/")
		}
		if hasComponents != isDescribed {
			t.Errorf("%s: components exist: %t, described: %t", format, hasComponents, isDescribed)
		}
	}
}

func TestMongoProjectsNameTheirDatabase(t *testing.T) {
	for name, want := range map[string]string{"shop": "shop", "my.shop v2": "my_shop_v2", "...": "app", "admin": "admin_app", "Admin": "Admin_app", "local": "local_app", "config!": "config_app", "administrator": "administrator", strings.Repeat("a", 90): strings.Repeat("a", 50)} {
		files, err := Project{Name: name, Module: "shop", Formats: []models.Format{models.JSON}, Database: models.Mongo, FibrilVersion: "v0.1.0"}.Files()
		if err != nil {
			t.Fatal(err)
		}
		contents := map[string]string{}
		for _, file := range files {
			contents[file.Path] = string(file.Content)
		}
		if !strings.Contains(contents[".env.example"], "\nMONGO_DB="+want+"\n") || contents[".env"] != contents[".env.example"] {
			t.Errorf("%s: %s", name, contents[".env.example"])
		}
		if !strings.Contains(contents[".gitignore"], "\n.env\n") || contents["pkgs/heartbeat/new.go"] != "" {
			t.Errorf("%s: .env is not ignored, or the heartbeat is still there", name)
		}
	}
}
