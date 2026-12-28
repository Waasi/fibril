package engine

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/waasi/fibril/pkgs/models"
)

func Write(root string, files []models.File, options Options) (models.Report, error) {
	var report models.Report
	for _, file := range files {
		target := filepath.Join(root, filepath.FromSlash(file.Path))
		current, err := os.ReadFile(target)
		exists := err == nil
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return report, err
		}
		list := destination(&report, file, exists, bytes.Equal(current, file.Content), options.Force)
		if list != &report.Skipped && !options.DryRun {
			if err := save(target, file); err != nil {
				return report, err
			}
		}
		*list = append(*list, file.Path)
	}
	return report, nil
}

func destination(report *models.Report, file models.File, exists, identical, force bool) *[]string {
	switch {
	case !exists:
		return &report.Created
	case identical:
		return &report.Skipped
	case file.Update:
		return &report.Updated
	case force:
		return &report.Overwritten
	}
	return &report.Skipped
}

func save(target string, file models.File) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(target, file.Content, 0o644); err != nil {
		return err
	}
	if file.Executable {
		return os.Chmod(target, 0o755)
	}
	return nil
}
