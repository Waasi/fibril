package main

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/models"
)

func (plan *authPlan) removeSettings(root string) error {
	remaining, err := plan.remainingFiles(root)
	if err != nil {
		return err
	}
	kept := plan.parts.settings(plan.provider, "")
	var unused []string
	for _, setting := range plan.change.parts.settings(plan.change.from, "") {
		name := settingName(setting)
		if slices.ContainsFunc(kept, func(other string) bool { return settingName(other) == name }) {
			continue
		}
		if !mentions(remaining, name) {
			unused = append(unused, setting)
			plan.change.unused = append(plan.change.unused, name)
		}
	}
	example, err := plan.contentOf(root, exampleSettings)
	if err != nil || example == nil {
		return err
	}
	lines := slices.DeleteFunc(strings.SplitAfter(string(example), "\n"), func(line string) bool {
		return slices.Contains(unused, strings.TrimSpace(line))
	})
	if updated := strings.Join(lines, ""); updated != string(example) {
		plan.replace(models.File{Path: exampleSettings, Content: []byte(updated), Update: true})
	}
	return nil
}

func (plan *authPlan) addSettings(root string) error {
	server, err := plan.serverAfterwards(root)
	if err != nil {
		return err
	}
	hasAlgorithm := plan.provider != passwordProvider || mentions(server, algorithmSetting)
	if !hasAlgorithm {
		plan.manual = append(plan.manual, "This project always hashes passwords with argon2id. To choose with "+algorithmSetting+" in .env, add this to password.Settings{...} in cmd/server, and the check right after password.New(...), and import \"errors\" if the file doesn't yet. Then run the command again:\n  Algorithm: os.Getenv(\""+algorithmSetting+"\"),\n\n  if invalid, isHashing := errors.AsType[password.InvalidSetting](err); isHashing {\n  \tlog.Fatalf(\""+algorithmSetting+": %v\", invalid.Err)\n  }")
	}
	for name, key := range map[string]string{exampleSettings: "", localSettings: newTokenKey()} {
		settings := slices.DeleteFunc(slices.Clone(plan.parts.settings(plan.provider, key)), func(setting string) bool {
			return !hasAlgorithm && settingName(setting) == algorithmSetting
		})
		if err := plan.addLines(root, name, settings); err != nil {
			return err
		}
	}
	return nil
}

func (plan *authPlan) serverAfterwards(root string) ([]models.File, error) {
	server, err := readPackage(root, "cmd/server")
	if err != nil {
		return nil, err
	}
	for _, file := range plan.files {
		index := slices.IndexFunc(server, func(other models.File) bool { return other.Path == file.Path })
		switch {
		case index >= 0 && (file.Update || plan.isForced || slices.Contains(plan.outdated, file.Path)):
			server[index].Content = file.Content
		case index < 0 && path.Dir(file.Path) == "cmd/server":
			server = append(server, file)
		}
	}
	return server, nil
}

func settingName(setting string) string {
	name, _, _ := strings.Cut(setting, "=")
	return name
}

func (plan *authPlan) remainingFiles(root string) ([]models.File, error) {
	var remaining []models.File
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			isAnotherProject := name != root && (exists(name, "go.mod") || exists(name, ".git"))
			if isAnotherProject || slices.Contains([]string{".git", "node_modules", "vendor", "evidence"}, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > largestSource || slices.Contains(plan.change.removed, relative) {
			return nil
		}
		content := contentIn(plan.files, relative)
		if content == nil {
			if content, err = os.ReadFile(name); err != nil {
				return err
			}
		}
		remaining = append(remaining, models.File{Path: relative, Content: content})
		return nil
	})
	return remaining, err
}

func exists(folder, name string) bool {
	_, err := os.Lstat(filepath.Join(folder, name))
	return err == nil
}

func mentions(files []models.File, setting string) bool {
	name := regexp.MustCompile(`\b` + regexp.QuoteMeta(setting) + `\b`)
	return slices.ContainsFunc(files, func(file models.File) bool {
		isSettings := strings.HasPrefix(path.Base(file.Path), localSettings)
		return !isSettings && path.Ext(file.Path) != ".md" && !bytes.ContainsRune(file.Content, 0) && name.Match(file.Content)
	})
}
