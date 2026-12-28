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

func PlanRemoval(root string, resource models.Resource, lock lockfile.Lock) (Removal, error) {
	var removal Removal
	for _, parent := range resourceFolders {
		folder := path.Join(parent, resource.Package())
		files, err := listFiles(root, folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Removal{}, err
		}
		removal.Folders = append(removal.Folders, folder)
		removal.Files = append(removal.Files, files...)
	}
	if len(removal.Folders) == 0 {
		return Removal{}, fmt.Errorf("%w: %s", ErrNotFound, resource.Name())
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
	for _, folder := range removal.Folders {
		if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(folder))); err != nil {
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
