package resource

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/models"
)

func FindLeftovers(root string, folders []string, wanted []models.File, replaceable []string, lock lockfile.Lock) (Leftovers, error) {
	var leftovers Leftovers
	isWanted := map[string]bool{}
	for _, file := range wanted {
		isWanted[file.Path] = true
	}
	for _, folder := range folders {
		files, err := listFiles(root, folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Leftovers{}, err
		}
		for _, file := range files {
			source := strings.Replace(file, "_templ.go", ".templ", 1)
			switch {
			case isWanted[source]:
			case !slices.Contains(replaceable, source):
				if source == file {
					leftovers.Kept = append(leftovers.Kept, file)
				}
			default:
				leftovers.Stale.Paths = append(leftovers.Stale.Paths, file)
				leftovers.Stale.Files = append(leftovers.Stale.Files, file)
			}
		}
	}
	for _, file := range leftovers.Stale.Files {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return Leftovers{}, err
		}
		if !strings.HasSuffix(path.Base(file), "_templ.go") && !lock.IsPristine(file, content) {
			leftovers.Stale.Edited = append(leftovers.Stale.Edited, file)
		}
	}
	return leftovers, nil
}
