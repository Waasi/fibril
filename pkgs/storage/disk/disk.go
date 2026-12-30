package disk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/waasi/fibril/pkgs/storage"
)

func (store *Storage) Upload(_ context.Context, upload storage.Upload) (storage.Link, error) {
	size, err := storage.UploadSize(upload.Key)
	if err != nil {
		return storage.Link{}, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if err := store.writeDetails(upload.Key, details{Type: upload.Type, CreatedAt: time.Now().UTC()}); err != nil {
		return storage.Link{}, err
	}
	if err := os.WriteFile(store.path(upload.Key)+partialSuffix, nil, fileMode); err != nil {
		return storage.Link{}, err
	}
	link := storage.Link{Key: upload.Key, ExpiresAt: time.Now().Add(upload.Lifetime), Parts: storage.Parts(size, partSize)}
	for index, part := range link.Parts {
		link.Parts[index].Method = "PUT"
		link.Parts[index].Headers = map[string]string{"Content-Type": upload.Type}
		link.Parts[index].URL = store.sign("PUT", upload.Key, link.ExpiresAt, map[string]string{
			offsetParameter: strconv.FormatInt(part.Offset, 10),
			sizeParameter:   strconv.FormatInt(part.Size, 10),
			typeParameter:   upload.Type,
		})
	}
	return link, nil
}

func (store *Storage) Check(_ context.Context, key string) (storage.Stored, error) {
	size, err := storage.UploadSize(key)
	if err != nil {
		return storage.Stored{}, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if err := store.finish(key, size); err != nil {
		return storage.Stored{}, err
	}
	known, err := store.readDetails(key)
	if err != nil {
		return storage.Stored{}, err
	}
	content, err := os.Open(store.path(key))
	if err != nil {
		return storage.Stored{}, err
	}
	start, err := io.ReadAll(io.LimitReader(content, storage.StartLength))
	if err = errors.Join(err, content.Close()); err != nil {
		return storage.Stored{}, err
	}
	return storage.Stored{Key: key, Type: known.Type, Size: size, Version: known.CreatedAt.String(), Start: start}, nil
}

func (store *Storage) Keep(_ context.Context, stored storage.Stored, kept storage.Kept) (err error) {
	if err := errors.Join(storage.CheckKey(stored.Key), storage.CheckKept(kept.Key)); err != nil {
		return err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	known, err := store.readDetails(stored.Key)
	if errors.Is(err, fs.ErrNotExist) || err == nil && known.CreatedAt.String() != stored.Version {
		return storage.ErrChanged
	}
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, store.remove(kept.Key))
		}
	}()
	if err := store.writeDetails(kept.Key, details{Type: kept.Type, Disposition: kept.Disposition, CreatedAt: time.Now().UTC()}); err != nil {
		return err
	}
	return os.Link(store.path(stored.Key), store.path(kept.Key))
}

func (store *Storage) Download(_ context.Context, key string, lifetime time.Duration) (string, error) {
	if err := storage.CheckKey(key); err != nil {
		return "", err
	}
	return store.sign("GET", key, time.Now().Add(lifetime), nil), nil
}

func (store *Storage) Delete(_ context.Context, key string) error {
	if err := storage.CheckKey(key); err != nil {
		return err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.remove(key)
}

func (store *Storage) Clean(_ context.Context, before time.Time) (int, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	entries, err := os.ReadDir(filepath.Join(store.folder, uploadFolder))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		name, isDetails := strings.CutSuffix(entry.Name(), detailsSuffix)
		key := uploadFolder + "/" + name
		if !isDetails || storage.CheckKey(key) != nil {
			continue
		}
		known, err := store.readDetails(key)
		if err != nil {
			return count, err
		}
		if known.CreatedAt.Before(before) {
			if err := store.remove(key); err != nil {
				return count, err
			}
			count++
		}
	}
	return count, nil
}

func (store *Storage) finish(key string, size int64) error {
	if _, err := os.Stat(store.path(key)); err == nil {
		return nil
	}
	parts := storage.Parts(size, partSize)
	for _, part := range parts {
		if _, err := os.Stat(store.marker(key, part.Offset)); errors.Is(err, fs.ErrNotExist) {
			return storage.ErrNotUploaded
		} else if err != nil {
			return err
		}
	}
	if err := os.Rename(store.path(key)+partialSuffix, store.path(key)); err != nil {
		return err
	}
	for _, part := range parts {
		if err := os.Remove(store.marker(key, part.Offset)); err != nil {
			return err
		}
	}
	return nil
}

func (store *Storage) remove(key string) error {
	markers, err := filepath.Glob(store.path(key) + partSuffix + "*")
	if err != nil {
		return err
	}
	for _, path := range append(markers, store.path(key)+partialSuffix, store.path(key), store.path(key)+detailsSuffix) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (store *Storage) path(key string) string {
	return filepath.Join(store.folder, filepath.FromSlash(key))
}

func (store *Storage) marker(key string, offset int64) string {
	return store.path(key) + partSuffix + strconv.FormatInt(offset, 10)
}

func (store *Storage) writeDetails(key string, known details) error {
	content, err := json.Marshal(known)
	if err != nil {
		return err
	}
	return writeWhole(store.path(key)+detailsSuffix, content)
}

func (store *Storage) readDetails(key string) (details, error) {
	content, err := os.ReadFile(store.path(key) + detailsSuffix)
	if err != nil {
		return details{}, err
	}
	var known details
	if err := json.Unmarshal(content, &known); err != nil {
		return details{}, fmt.Errorf("read the details of %s: %w", key, err)
	}
	return known, nil
}

func writeWhole(path string, content []byte) error {
	partial := path + partialSuffix
	if err := os.WriteFile(partial, content, fileMode); err != nil {
		return err
	}
	return os.Rename(partial, path)
}
