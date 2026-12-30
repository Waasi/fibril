package disk

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

func New(folder string) (*Storage, error) {
	absolute, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{uploadFolder, "files", "public"} {
		if err := os.MkdirAll(filepath.Join(absolute, name), folderMode); err != nil {
			return nil, fmt.Errorf("create the storage folder: %w", err)
		}
	}
	secret, err := readSecret(filepath.Join(absolute, secretFile))
	if err != nil {
		return nil, fmt.Errorf("read the key that signs links: %w", err)
	}
	return &Storage{folder: absolute, secret: secret, mutex: &sync.RWMutex{}}, nil
}

func readSecret(path string) ([]byte, error) {
	secret, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		secret = make([]byte, secretLength)
		if _, err := rand.Read(secret); err != nil {
			return nil, err
		}
		return secret, writeWhole(path, secret)
	}
	if err == nil && len(secret) != secretLength {
		return nil, fmt.Errorf("%s has %d bytes, want %d: delete it to get a new one", path, len(secret), secretLength)
	}
	return secret, err
}
