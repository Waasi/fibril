package lockfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"

	"github.com/waasi/fibril/pkgs/models"
)

func Read(root string) (Lock, error) {
	content, err := os.ReadFile(filepath.Join(root, Filename))
	if errors.Is(err, fs.ErrNotExist) {
		return Lock{}, nil
	}
	if err != nil {
		return nil, err
	}
	lock := Lock{}
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, fmt.Errorf("read %s: %w", Filename, err)
	}
	return lock, nil
}

func (lock Lock) Save(root string) error {
	content, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, Filename), append(content, '\n'), 0o644)
}

func (lock Lock) IsPristine(path string, content []byte) bool {
	return lock[path] == checksum(content)
}

func (lock Lock) Record(files []models.File, written []string) {
	paths := map[string]bool{}
	for _, path := range written {
		paths[path] = true
	}
	for _, file := range files {
		if paths[file.Path] && isRecorded(file.Path) {
			lock[file.Path] = checksum(file.Content)
		}
	}
}

func (lock Lock) Has(path string) bool {
	_, isKnown := lock[path]
	return isKnown
}

func (lock Lock) Forget(paths []string) {
	for _, path := range paths {
		delete(lock, path)
	}
}

func isRecorded(path string) bool {
	for _, pattern := range recordedPatterns {
		if matched, err := pathpkg.Match(pattern, path); err == nil && matched {
			return true
		}
	}
	return false
}

func checksum(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
