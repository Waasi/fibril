package memory

import (
	"context"
	"crypto/rand"
	"maps"
	"slices"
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
	store.uploads[upload.Key], store.started[upload.Key] = map[int64][]byte{}, time.Now()
	created := storage.Link{Key: upload.Key, ExpiresAt: time.Now().Add(upload.Lifetime), Parts: storage.Parts(size, partSize)}
	for index, part := range created.Parts {
		created.Parts[index].Method = "PUT"
		created.Parts[index].Headers = map[string]string{"Content-Type": upload.Type}
		created.Parts[index].URL = store.sign(link{
			method: "PUT", key: upload.Key, mediaType: upload.Type, offset: part.Offset, size: part.Size, expires: created.ExpiresAt,
		})
	}
	return created, nil
}

func (store *Storage) Check(_ context.Context, key string) (storage.Stored, error) {
	size, err := storage.UploadSize(key)
	if err != nil {
		return storage.Stored{}, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.files[key] == nil {
		var content []byte
		for _, part := range storage.Parts(size, partSize) {
			content = append(content, store.uploads[key][part.Offset]...)
		}
		if int64(len(content)) != size {
			return storage.Stored{}, storage.ErrNotUploaded
		}
		store.files[key] = &file{content: content, mediaType: store.typeOf(key), version: rand.Text()}
		delete(store.uploads, key)
	}
	found := store.files[key]
	return storage.Stored{
		Key: key, Type: found.mediaType, Size: size, Version: found.version,
		Start: slices.Clone(found.content[:min(size, storage.StartLength)]),
	}, nil
}

func (store *Storage) Keep(_ context.Context, stored storage.Stored, kept storage.Kept) error {
	if err := storage.CheckKept(kept.Key); err != nil {
		return err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found := store.files[stored.Key]
	if found == nil || found.version != stored.Version {
		return storage.ErrChanged
	}
	store.files[kept.Key] = &file{content: found.content, mediaType: kept.Type, disposition: kept.Disposition, version: rand.Text()}
	return nil
}

func (store *Storage) Download(_ context.Context, key string, lifetime time.Duration) (string, error) {
	if err := storage.CheckKey(key); err != nil {
		return "", err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.sign(link{method: "GET", key: key, expires: time.Now().Add(lifetime)}), nil
}

func (store *Storage) Delete(_ context.Context, key string) error {
	if err := storage.CheckKey(key); err != nil {
		return err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.remove(key)
	return nil
}

func (store *Storage) Clean(_ context.Context, before time.Time) (int, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	count := 0
	for key, started := range store.started {
		if started.Before(before) {
			store.remove(key)
			count++
		}
	}
	return count, nil
}

func (store *Storage) Keys() []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return slices.Sorted(maps.Keys(store.files))
}

func (store *Storage) remove(key string) {
	delete(store.files, key)
	delete(store.uploads, key)
	delete(store.started, key)
}

func (store *Storage) typeOf(key string) string {
	for _, known := range store.links {
		if known.key == key && known.method == "PUT" {
			return known.mediaType
		}
	}
	return ""
}

func (store *Storage) sign(created link) string {
	signature := rand.Text()
	store.links[signature] = created
	return address + created.key + "?signature=" + signature
}
