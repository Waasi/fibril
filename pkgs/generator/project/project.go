package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"github.com/waasi/fibril/pkgs/models"
)

func Find(start string) (Project, error) {
	folder, err := filepath.Abs(start)
	if err != nil {
		return Project{}, err
	}
	for {
		content, err := os.ReadFile(filepath.Join(folder, ConfigFilename))
		if err == nil {
			return load(folder, content)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return Project{}, err
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return Project{}, ErrNoProject
		}
		folder = parent
	}
}

func FindWithDatabase(start string) (Project, error) {
	found, err := Find(start)
	if err == nil && found.Config.Database == models.NoDatabase {
		return Project{}, ErrNoDatabase
	}
	return found, err
}

func (project Project) ParseResource(name string) (models.Resource, error) {
	if project.Config.Database == models.NoDatabase {
		return models.ParseResource(name)
	}
	return models.ParseModelResource(name)
}

func (project Project) CheckVersion(current string) error {
	return project.checkVersion(oldestSupported, current)
}

func (project Project) CheckMailVersion(current string) error {
	return project.checkVersion(firstWithMail, current)
}

func (project Project) CheckStorageVersion(current string) error {
	return project.checkVersion(firstWithStorage, current)
}

func (project Project) CheckAuthVersion(current string) error {
	return project.checkVersion(firstWithAuth, current)
}

func (project Project) CheckPasswordVersion(current string) error {
	return project.checkVersion(firstWithHashes, current)
}

func (project Project) CheckAccessVersion(current string) error {
	return project.checkVersion(firstWithAccess, current)
}

func (project Project) checkVersion(oldest, current string) error {
	version := project.FibrilVersion
	if version == "" || semver.Compare(version, oldest) >= 0 || semver.Compare(version, current) >= 0 {
		return nil
	}
	return fmt.Errorf("%w: it has %s. Run go get %s@%s && go mod tidy, then run this again", ErrOldFibril, version, modulePath, semver.Canonical(current))
}

func ConfigFile(config models.Config) (models.File, error) {
	content, err := json.MarshalIndent(config, "", "  ")
	return models.File{Path: ConfigFilename, Content: append(content, '\n')}, err
}

func load(root string, content []byte) (Project, error) {
	project := Project{Root: root}
	if err := json.Unmarshal(content, &project.Config); err != nil {
		return Project{}, fmt.Errorf("read %s: %w", ConfigFilename, err)
	}
	names := make([]string, 0, len(project.Config.Formats))
	for _, format := range project.Config.Formats {
		names = append(names, string(format))
	}
	formats, err := models.ParseFormats(names)
	if err != nil {
		return Project{}, fmt.Errorf("read %s: %w", ConfigFilename, err)
	}
	project.Config.Formats = formats
	if project.Config.Database, err = models.ParseDatabase(string(project.Config.Database)); err != nil {
		return Project{}, fmt.Errorf("read %s: %w", ConfigFilename, err)
	}
	return project, project.loadModule()
}

func (project *Project) loadModule() error {
	path := filepath.Join(project.Root, "go.mod")
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := modfile.Parse(path, content, nil)
	if err != nil {
		return err
	}
	if file.Module != nil {
		project.Module = file.Module.Mod.Path
	}
	if file.Go != nil {
		project.GoVersion = file.Go.Version
	}
	project.FibrilVersion = fibrilVersion(file)
	for _, tool := range file.Tool {
		project.Tools = append(project.Tools, tool.Path)
	}
	return nil
}

func fibrilVersion(file *modfile.File) string {
	for _, replaced := range file.Replace {
		if replaced.Old.Path == modulePath {
			return ""
		}
	}
	for _, required := range file.Require {
		if required.Mod.Path == modulePath {
			return required.Mod.Version
		}
	}
	return ""
}
