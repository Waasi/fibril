package scaffold

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
)

func eachProject() []Project {
	var projects []Project
	for _, formats := range [][]models.Format{{models.HTML}, {models.JSON}, {models.XML}, {models.HTML, models.JSON}, {models.HTML, models.JSON, models.XML}} {
		projects = append(projects,
			Project{Name: "shop", Module: "shop", Formats: formats, Database: models.NoDatabase, FibrilVersion: "v0.1.0"},
			Project{Name: "shop", Module: "shop", Formats: formats, Database: models.Mongo, FibrilVersion: "v0.1.0"},
			Project{Name: "shop", Module: "shop", Formats: formats, Database: models.Mongo, Compose: true, FibrilVersion: "v0.1.0"},
		)
	}
	return projects
}

func contentsOf(t *testing.T, files []models.File, err error) map[string][]byte {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string][]byte{}
	for _, file := range files {
		if _, isRepeated := contents[file.Path]; isRepeated {
			t.Errorf("%s is written twice", file.Path)
		}
		contents[file.Path] = file.Content
	}
	return contents
}

func TestEveryProjectHasInstructionsForEveryAgent(t *testing.T) {
	for _, project := range eachProject() {
		files, err := project.Files()
		contents := contentsOf(t, files, err)
		if !strings.HasPrefix(string(contents["AGENTS.md"]), "# Working in this repo\n") || !strings.Contains(string(contents["AGENTS.md"]), "\n## View formats\n") {
			t.Errorf("%v: AGENTS.md doesn't have the instructions:\n%s", project, contents["AGENTS.md"])
		}
		if got := string(contents["CLAUDE.md"]); got != "@AGENTS.md\n" {
			t.Errorf("%v: CLAUDE.md is %q", project, got)
		}
		shared := contents[".agents/skills/fibril/SKILL.md"]
		if !strings.HasPrefix(string(shared), "---\nname: fibril\ndescription: ") {
			t.Errorf("%v: the skill is %q", project, shared)
		}
		if !bytes.Equal(shared, contents[".claude/skills/fibril/SKILL.md"]) {
			t.Errorf("%v: the two copies of the skill differ", project)
		}
	}
}

func TestInstructionsNameNoAgent(t *testing.T) {
	for _, project := range eachProject() {
		files, err := project.InstructionFiles()
		for name, content := range contentsOf(t, files, err) {
			if name == "CLAUDE.md" {
				continue
			}
			for _, specific := range []string{"claude", "codex", "cursor", "gemini", "allowed-tools", "$arguments", "mcp", "subagent", "slash command", "plugin"} {
				if strings.Contains(strings.ToLower(string(content)), specific) {
					t.Errorf("%s mentions %s", name, specific)
				}
			}
			if name != "AGENTS.md" {
				_, rest, _ := strings.Cut(string(content), "---\n")
				header, _, _ := strings.Cut(rest, "\n---\n")
				if lines := strings.Split(header, "\n"); len(lines) != 2 {
					t.Errorf("%s has more than a name and a description:\n%s", name, header)
				}
			}
		}
	}
}

func TestInstructionsOfEarlierVersionsAreRecognized(t *testing.T) {
	json, pages, both := []models.Format{models.JSON}, []models.Format{models.HTML}, []models.Format{models.HTML, models.JSON}
	for name, project := range map[string]Project{
		"plain": {Formats: json, Database: models.NoDatabase},
		"shop":  {Formats: both, Database: models.Mongo},
		"boxed": {Formats: pages, Database: models.Mongo, Compose: true},
	} {
		written, err := os.ReadFile(filepath.Join("testdata", "v0.6.0", name+".golden"))
		if err != nil {
			t.Fatal(err)
		}
		withOtherSettings := project
		withOtherSettings.Formats = []models.Format{models.XML}
		withOtherSettings.Compose = !project.Compose
		for _, current := range []Project{project, withOtherSettings} {
			if isGenerated, err := current.HasWritten(written); err != nil || !isGenerated {
				t.Errorf("%s: the text of v0.6.0 isn't recognized: %v", name, err)
			}
			for _, edited := range []string{"", "@AGENTS.md\n", string(written) + "\nUse tabs.\n", strings.Replace(string(written), "make lint", "make check", 1)} {
				if isGenerated, err := current.HasWritten([]byte(edited)); err != nil || isGenerated {
					t.Errorf("%s: an edited text is taken for a generated one: %v", name, err)
				}
			}
		}
	}
}
