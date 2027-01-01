package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

const (
	guideFile    = "AGENTS.md"
	claudeFile   = "CLAUDE.md"
	sharedSkill  = ".agents/skills/fibril/SKILL.md"
	claudeSkill  = ".claude/skills/fibril/SKILL.md"
	importsGuide = "@AGENTS.md\n"
	movesText    = "replace all of its text with this line"
)

var oldGuide = func() string {
	written, err := os.ReadFile("../../pkgs/generator/scaffold/testdata/v0.6.0/shop.golden")
	if err != nil {
		panic(err)
	}
	return string(written)
}()

func currentGuide(t *testing.T) string {
	t.Helper()
	files, err := scaffold.Project{Formats: []models.Format{models.JSON}, Database: models.Mongo}.InstructionFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Path == guideFile {
			return string(file.Content)
		}
	}
	t.Fatal("there is no guide")
	return ""
}

func removeSeed(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func seedOlderProject(t *testing.T) string {
	t.Helper()
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, claudeFile, oldGuide)
	removeSeed(t, root, guideFile, sharedSkill)
	return root
}

func seedNewProject(t *testing.T) string {
	t.Helper()
	root := seedOlderProject(t)
	mustGenerate(t)
	writeSeed(t, root, claudeSkill, readSeed(t, root, sharedSkill))
	return root
}

func mustGenerate(t *testing.T, args ...string) string {
	t.Helper()
	if len(args) == 0 {
		args = []string{"migration", "add_currency"}
	}
	output, err := execute(t, "", append([]string{"g"}, args...)...)
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	return output
}

func recordSkills(t *testing.T, root string) {
	t.Helper()
	lock, err := lockfile.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte(readSeed(t, root, sharedSkill))
	lock.Record([]models.File{{Path: sharedSkill, Content: content}, {Path: claudeSkill, Content: content}}, []string{sharedSkill, claudeSkill})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
}

func expectSeed(t *testing.T, root, name, want string) {
	t.Helper()
	if got := readSeed(t, root, name); got != want {
		t.Errorf("%s is\n%s\nnot\n%s", name, got, want)
	}
}

func TestEveryGeneratorAddsInstructionsToOlderProjects(t *testing.T) {
	for _, args := range [][]string{
		{"handler", "orders", "index"},
		{"model", "invoice", "title:string!"},
		{"resource", "invoice", "title:string!"},
		{"migration", "add_currency"},
		{"mailer", "welcome"},
	} {
		root := seedOlderProject(t)
		guide, skill := currentGuide(t), readSeed(t, root, claudeSkill)
		output := mustGenerate(t, args...)
		expectSeed(t, root, guideFile, guide)
		expectSeed(t, root, claudeFile, importsGuide)
		expectSeed(t, root, sharedSkill, skill)
		expectSeed(t, root, claudeSkill, skill)
		for _, line := range []string{"create  " + guideFile, "create  " + sharedSkill, "update  " + claudeFile} {
			if !strings.Contains(output, line) {
				t.Errorf("%v doesn't say %q:\n%s", args, line, output)
			}
		}
		if strings.Contains(output, movesText) {
			t.Errorf("%v: nothing has to be moved:\n%s", args, output)
		}
		if again := mustGenerate(t, "migration", "later"); strings.Contains(again, "coding agents") {
			t.Errorf("%v: the second run mentions the instructions:\n%s", args, again)
		}
	}
}

func TestAnEditedClaudeFileIsKept(t *testing.T) {
	root := seedOlderProject(t)
	edited := readSeed(t, root, claudeFile) + "\nUse tabs.\n"
	writeSeed(t, root, claudeFile, edited)
	output := mustGenerate(t, "migration", "add_currency", "--force")
	expectSeed(t, root, claudeFile, edited)
	if !strings.HasPrefix(readSeed(t, root, guideFile), "# Working in this repo\n") || strings.Contains(readSeed(t, root, guideFile), "Use tabs.") {
		t.Errorf("AGENTS.md is\n%s", readSeed(t, root, guideFile))
	}
	if !strings.Contains(output, movesText) || !strings.Contains(output, "\n  @AGENTS.md") {
		t.Errorf("nothing says what to move:\n%s", output)
	}
	if again := mustGenerate(t, "migration", "later"); strings.Contains(again, movesText) {
		t.Errorf("the step is repeated:\n%s", again)
	}
	expectSeed(t, root, claudeFile, edited)
}

func TestAClaudeFileThatImportsTheGuideHasNothingToMove(t *testing.T) {
	root := seedOlderProject(t)
	own := "@AGENTS.md\n\nUse tabs.\n"
	writeSeed(t, root, claudeFile, own)
	if output := mustGenerate(t); strings.Contains(output, movesText) {
		t.Errorf("there is nothing to move:\n%s", output)
	}
	expectSeed(t, root, claudeFile, own)
}

func TestInstructionsFollowTheProjectsSettings(t *testing.T) {
	root := seedOlderProject(t)
	writeSeed(t, root, "fibril.json", `{"formats": ["json", "xml"], "db": "mongo"}`)
	writeSeed(t, root, "compose.yaml", "services: {}\n")
	mustGenerate(t)
	expectSeed(t, root, claudeFile, importsGuide)
	for _, text := range []string{"`json`, `xml`", "docker compose up"} {
		if !strings.Contains(readSeed(t, root, guideFile), text) {
			t.Errorf("AGENTS.md misses %s", text)
		}
	}
}

func TestAProjectsOwnInstructionsAreKept(t *testing.T) {
	root := seedOlderProject(t)
	claude := readSeed(t, root, claudeFile)
	writeSeed(t, root, guideFile, "Use tabs.\n")
	if output := mustGenerate(t); strings.Contains(output, movesText) || strings.Contains(output, guideFile) {
		t.Errorf("the project has its own AGENTS.md:\n%s", output)
	}
	expectSeed(t, root, guideFile, "Use tabs.\n")
	expectSeed(t, root, claudeFile, claude)
}

func linkSeed(t *testing.T, root, name, target string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
}

func TestLinkedInstructionsKeepTheirText(t *testing.T) {
	for link, target := range map[string]string{guideFile: claudeFile, claudeFile: guideFile} {
		root := seedOlderProject(t)
		text := readSeed(t, root, claudeFile)
		removeSeed(t, root, claudeFile)
		writeSeed(t, root, target, text)
		linkSeed(t, root, link, target)
		if output := mustGenerate(t); strings.Contains(output, claudeFile) || strings.Contains(output, guideFile) {
			t.Errorf("%s links to %s, so there is nothing to do:\n%s", link, target, output)
		}
		expectSeed(t, root, guideFile, text)
		expectSeed(t, root, claudeFile, text)
	}
}

func TestALinkToAnotherFileIsNotWrittenThrough(t *testing.T) {
	root := seedOlderProject(t)
	text := readSeed(t, root, claudeFile)
	removeSeed(t, root, claudeFile)
	writeSeed(t, root, "docs/rules.md", text)
	linkSeed(t, root, claudeFile, "docs/rules.md")
	if output := mustGenerate(t); !strings.Contains(output, movesText) {
		t.Errorf("nothing says what to do with the link:\n%s", output)
	}
	expectSeed(t, root, "docs/rules.md", text)
	expectSeed(t, root, guideFile, currentGuide(t))
}

func TestAnInterruptedRunIsFinishedByTheNext(t *testing.T) {
	root := seedOlderProject(t)
	writeSeed(t, root, guideFile, currentGuide(t))
	mustGenerate(t)
	expectSeed(t, root, claudeFile, importsGuide)
}

func TestAMissingClaudeFileStaysMissing(t *testing.T) {
	root := seedOlderProject(t)
	removeSeed(t, root, claudeFile, claudeSkill)
	mustGenerate(t)
	if isFile(root, claudeFile) || isFile(root, claudeSkill) {
		t.Error("files for Claude Code came back")
	}
	if !isFile(root, guideFile) || !isFile(root, sharedSkill) {
		t.Error("the shared instructions are missing")
	}
}

func TestAnEditedSkillIsCopied(t *testing.T) {
	root := seedOlderProject(t)
	edited := readSeed(t, root, claudeSkill) + "- Use tabs.\n"
	writeSeed(t, root, claudeSkill, edited)
	mustGenerate(t)
	expectSeed(t, root, claudeSkill, edited)
	expectSeed(t, root, sharedSkill, edited)
	removeSeed(t, root, sharedSkill)
	mustGenerate(t, "migration", "later")
	if isFile(root, sharedSkill) {
		t.Error("a deleted copy came back")
	}
}

func TestDeletedInstructionsStayDeleted(t *testing.T) {
	root := seedNewProject(t)
	removeSeed(t, root, guideFile, sharedSkill)
	if output := mustGenerate(t, "migration", "later"); strings.Contains(output, "coding agents") {
		t.Errorf("the output mentions them:\n%s", output)
	}
	if isFile(root, guideFile) || isFile(root, sharedSkill) {
		t.Error("deleted instructions came back")
	}
}

func TestAnEditToOneCopyOfTheSkillIsReported(t *testing.T) {
	for edited, other := range map[string]string{sharedSkill: claudeSkill, claudeSkill: sharedSkill} {
		root := seedNewProject(t)
		recordSkills(t, root)
		original := readSeed(t, root, edited)
		writeSeed(t, root, edited, original+"- Use tabs.\n")
		want := "You changed " + edited + ", but not its copy " + other
		for _, name := range []string{"first", "second"} {
			if output := mustGenerate(t, "migration", name); !strings.Contains(output, want) {
				t.Errorf("the %s run doesn't say %q:\n%s", name, want, output)
			}
		}
		expectSeed(t, root, edited, original+"- Use tabs.\n")
		expectSeed(t, root, other, original)
		writeSeed(t, root, other, original+"- Use tabs.\n")
		if output := mustGenerate(t, "migration", "third"); strings.Contains(output, "copy") {
			t.Errorf("equal copies are reported:\n%s", output)
		}
		writeSeed(t, root, other, original+"- Use spaces.\n")
		if output := mustGenerate(t, "migration", "fourth"); !strings.Contains(output, sharedSkill+" and "+claudeSkill+" differ") {
			t.Errorf("two edited copies are not reported:\n%s", output)
		}
	}
}

func TestADryRunShowsTheInstructionsItWouldAdd(t *testing.T) {
	root := seedOlderProject(t)
	before := relativeSnapshot(t, root)
	output := mustGenerate(t, "migration", "add_currency", "--dry-run")
	if !strings.Contains(output, "create  "+guideFile) || !strings.Contains(output, "update  "+claudeFile) {
		t.Errorf("the output misses them:\n%s", output)
	}
	if !maps.Equal(before, relativeSnapshot(t, root)) {
		t.Error("--dry-run changed files")
	}
}

func TestAGeneratorThatFailsAddsNoInstructions(t *testing.T) {
	root := seedOlderProject(t)
	if output, err := execute(t, "", "g", "migration", "not a name"); err == nil {
		t.Fatalf("the name was accepted:\n%s", output)
	}
	if isFile(root, guideFile) {
		t.Error("AGENTS.md was added")
	}
}
