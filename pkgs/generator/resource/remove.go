package resource

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/models"
)

func Paths(resource models.Resource) []string {
	var paths []string
	for _, parent := range resourceFolders {
		paths = append(paths, path.Join(parent, resource.Package()))
	}
	return paths
}

func PlanRemoval(root, name string, paths []string, lock lockfile.Lock) (Removal, error) {
	var removal Removal
	for _, wanted := range paths {
		files, err := listFiles(root, wanted)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Removal{}, err
		}
		removal.Paths = append(removal.Paths, wanted)
		removal.Files = append(removal.Files, files...)
	}
	if len(removal.Paths) == 0 {
		return Removal{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	for _, file := range removal.Files {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return Removal{}, err
		}
		if !strings.HasSuffix(file, "_templ.go") && !lock.IsPristine(file, content) {
			removal.Edited = append(removal.Edited, file)
		}
	}
	return removal, nil
}

func (removal Removal) Apply(root string) error {
	for _, target := range removal.Paths {
		if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(target))); err != nil {
			return err
		}
	}
	return nil
}

func listFiles(root, folder string) ([]string, error) {
	var files []string
	base := os.DirFS(root)
	err := fs.WalkDir(base, folder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return err
	})
	return files, err
}
