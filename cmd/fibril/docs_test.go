package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/waasi/fibril/pkgs/models"
)

const docsFolder = "../../docs"

var (
	internalSettings  = []string{"FIBRIL_ROUTES_FILE"}
	settingsOfOthers  = []string{"AWS_REGION", "GOOGLE_APPLICATION_CREDENTIALS"}
	settingReader     = regexp.MustCompile(`(?:Getenv|EnvOr|tokenDuration)\(\\?"([^"\\]+)\\?"|\w+(?:Variable|Setting)\s+= "([A-Z_]+)"`)
	variableName      = regexp.MustCompile(`[A-Z]+(?:_[A-Z]+)*`)
	templateAction    = regexp.MustCompile(`\[%.*?%\]`)
	exampleSetting    = regexp.MustCompile(`(?m)^([A-Z_]+)=`)
	documentedSetting = regexp.MustCompile("(?m)^\\| `([A-Z_]+)`")
	documentedFlag    = regexp.MustCompile("`(--[a-z-]+)")
	shellBlock        = regexp.MustCompile("(?s)```sh\n(.*?)\n\\s*```")
	layoutBlock       = regexp.MustCompile("\n```\n[^`]+\n```")
	inlineCommand     = regexp.MustCompile("`(fibril [^`]+)`")
	shellWord         = regexp.MustCompile(`'[^']*'|"[^"]*"|\S+`)
	generalSection    = regexp.MustCompile(`(?s)## Flags every command has\n(.*?)\n## `)
)

func TestDocsListEveryCommandAndFlag(t *testing.T) {
	page := readDocs(t, "reference/commands.md")
	general := generalSection.FindString(page)
	root := newRootCommand()
	root.PersistentFlags().VisitAll(func(flag *pflag.Flag) {
		if !strings.Contains(general, "`--"+flag.Name+"`") {
			t.Errorf("the flags of every command lack --%s", flag.Name)
		}
	})
	var documented []string
	for _, command := range runnable(root) {
		title := "## " + command.CommandPath()
		documented = append(documented, title)
		_, section, isThere := strings.Cut(page, "\n"+title+"\n")
		if !isThere {
			t.Errorf("add a section %q", title)
			continue
		}
		section, _, _ = strings.Cut(section, "\n## ")
		expectFlags(t, command, section)
		for _, alias := range command.Aliases {
			if !regexp.MustCompile(`\b` + alias + `\b`).MatchString(section) {
				t.Errorf("%s doesn't name its alias %s", title, alias)
			}
		}
	}
	for _, title := range regexp.MustCompile(`(?m)^## fibril .*$`).FindAllString(page, -1) {
		if !slices.Contains(documented, title) {
			t.Errorf("%q is not a command", title)
		}
	}
}

func expectFlags(t *testing.T, command *cobra.Command, section string) {
	t.Helper()
	var flags []string
	command.LocalNonPersistentFlags().VisitAll(func(flag *pflag.Flag) {
		if flag.Name == "help" {
			return
		}
		flags = append(flags, "--"+flag.Name)
		row := regexp.MustCompile("(?m)^\\| `--" + flag.Name + "[` ].*$").FindString(section)
		fallback := strings.Trim(flag.DefValue, "[]")
		if row == "" || fallback != "" && fallback != "false" && !strings.Contains(row, "`"+fallback+"`") {
			t.Errorf("%s: add a row for --%s with its default %q", command.CommandPath(), flag.Name, fallback)
		}
	})
	for _, match := range documentedFlag.FindAllStringSubmatch(section, -1) {
		if !slices.Contains(flags, match[1]) && match[1] != "--dry-run" && match[1] != "--force" {
			t.Errorf("%s has no flag %s", command.CommandPath(), match[1])
		}
	}
}

func TestDocsCommandsExist(t *testing.T) {
	checked := 0
	pages := docsPages(t)
	pages["README.md"] = readDocs(t, "../README.md")
	for name, page := range pages {
		var lines []string
		for _, block := range shellBlock.FindAllStringSubmatch(page, -1) {
			lines = append(lines, strings.Split(block[1], "\n")...)
		}
		for _, command := range inlineCommand.FindAllStringSubmatch(page, -1) {
			lines = append(lines, command[1])
		}
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "fibril ") && !strings.Contains(line, "<") {
				checked++
				if err := parseExample(line); err != nil {
					t.Errorf("%s: %s: %v", name, line, err)
				}
			}
		}
	}
	if checked < 30 {
		t.Errorf("only %d commands were checked", checked)
	}
}

func TestDocsShowTheSameLayoutAsTheReadme(t *testing.T) {
	_, section, _ := strings.Cut(readDocs(t, "../README.md"), "\n## Project layout\n")
	section, _, _ = strings.Cut(section, "\n## ")
	readme, page := layoutBlock.FindAllString(section, -1), layoutBlock.FindAllString(readDocs(t, "concepts/layout.md"), -1)
	if len(readme) != 2 || !slices.Equal(readme, page) {
		t.Errorf("README.md shows %d layouts:\n%s\nconcepts/layout.md shows %d:\n%s", len(readme), strings.Join(readme, "\n"), len(page), strings.Join(page, "\n"))
	}
}

func parseExample(line string) error {
	var words []string
	for _, word := range shellWord.FindAllString(line, -1) {
		words = append(words, strings.Trim(word, `'"`))
	}
	command, rest, err := newRootCommand().Find(words[1:])
	if err != nil {
		return err
	}
	return command.ParseFlags(rest)
}

func TestDocsListEverySetting(t *testing.T) {
	found := settingsInCode(t)
	for _, name := range []string{"MONGO_URI", "ADDRESS", "TOKEN_LIFETIME", "FRONTEND_URL", "APP_URL", "AWS_REGION", "CLERK_ISSUER", "MAIL_FROM", "FIBRIL_TEST_MONGO_URI"} {
		if !slices.Contains(found, name) {
			t.Errorf("the search for settings misses %s", name)
		}
	}
	var documented []string
	for _, match := range documentedSetting.FindAllStringSubmatch(readDocs(t, "reference/settings.md"), -1) {
		documented = append(documented, match[1])
		if !slices.Contains(found, match[1]) {
			t.Errorf("nothing reads %s", match[1])
		}
	}
	for _, name := range found {
		if !slices.Contains(documented, name) && !slices.Contains(internalSettings, name) {
			t.Errorf("add a row for %s", name)
		}
	}
}

func settingsInCode(t *testing.T) []string {
	t.Helper()
	found := slices.Clone(settingsOfOthers)
	for _, match := range exampleSetting.FindAllStringSubmatch(readDocs(t, "snippets/members/.env.example"), -1) {
		found = append(found, match[1])
	}
	for _, folder := range []string{"../../pkgs", "../../cmd"} {
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || strings.HasSuffix(path, "_test.go") || !strings.HasSuffix(strings.TrimSuffix(path, ".tmpl"), ".go") {
				return err
			}
			content, err := os.ReadFile(path)
			for _, match := range settingReader.FindAllStringSubmatch(string(content), -1) {
				found = append(found, variableName.FindAllString(templateAction.ReplaceAllString(match[1]+match[2], " "), -1)...)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func TestDocsListEveryConfigKey(t *testing.T) {
	page := readDocs(t, "reference/config.md")
	for field := range reflect.TypeFor[models.Config]().Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if !strings.Contains(page, "| `"+key+"` |") {
			t.Errorf("add a row for %s", key)
		}
	}
}

func runnable(command *cobra.Command) []*cobra.Command {
	var found []*cobra.Command
	if command.Runnable() && !command.Hidden {
		found = append(found, command)
	}
	for _, child := range command.Commands() {
		found = append(found, runnable(child)...)
	}
	return found
}

func docsPages(t *testing.T) map[string]string {
	t.Helper()
	pages := map[string]string{}
	err := filepath.WalkDir(docsFolder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() && (entry.Name() == "node_modules" || entry.Name() == "decisions") {
			return fs.SkipDir
		}
		if err != nil || filepath.Ext(path) != ".md" {
			return err
		}
		content, err := os.ReadFile(path)
		pages[path] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func readDocs(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(docsFolder, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
