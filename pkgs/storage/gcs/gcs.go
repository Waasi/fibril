package gcs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	gcs "cloud.google.com/go/storage"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/iterator"

	"github.com/waasi/fibril/pkgs/storage"
)

func (store Storage) Upload(ctx context.Context, upload storage.Upload) (storage.Link, error) {
	size, err := storage.UploadSize(upload.Key)
	if err != nil {
		return storage.Link{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	link := storage.Link{Key: upload.Key, ExpiresAt: time.Now().Add(upload.Lifetime), Parts: storage.Parts(size, partSize)}
	if len(link.Parts) == 1 {
		link.Parts[0].Method, link.Parts[0].Headers = http.MethodPut, map[string]string{"Content-Type": upload.Type}
		link.Parts[0].URL, err = store.sign(store.bucket, upload.Key, &gcs.SignedURLOptions{
			Method: http.MethodPut, Expires: link.ExpiresAt, ContentType: upload.Type, Headers: lengthOf(size),
		})
		return link, err
	}
	id, err := store.start(ctx, upload.Key, upload.Type)
	if err != nil {
		return storage.Link{}, err
	}
	var signing errgroup.Group
	signing.SetLimit(signingAtOnce)
	for index, part := range link.Parts {
		signing.Go(func() error {
			address, err := store.sign(store.bucket, upload.Key, &gcs.SignedURLOptions{
				Method: http.MethodPut, Expires: link.ExpiresAt, Headers: lengthOf(part.Size),
				QueryParameters: url.Values{"partNumber": {strconv.Itoa(index + 1)}, "uploadId": {id}},
			})
			link.Parts[index].Method, link.Parts[index].URL = http.MethodPut, address
			return err
		})
	}
	return link, signing.Wait()
}

func (store Storage) Check(ctx context.Context, key string) (storage.Stored, error) {
	size, err := storage.UploadSize(key)
	if err != nil {
		return storage.Stored{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel()
	stored, err := store.read(ctx, key)
	if errors.Is(err, storage.ErrNotUploaded) && size > partSize {
		if err := store.complete(ctx, key, size); err != nil {
			return storage.Stored{}, err
		}
		stored, err = store.read(ctx, key)
	}
	if err == nil && stored.Size != size {
		return storage.Stored{}, storage.ErrNotUploaded
	}
	return stored, err
}

func (store Storage) Keep(ctx context.Context, stored storage.Stored, kept storage.Kept) error {
	if err := storage.CheckKept(kept.Key); err != nil {
		return err
	}
	if _, err := storage.UploadSize(stored.Key); err != nil {
		return err
	}
	generation, err := strconv.ParseInt(stored.Version, 10, 64)
	if err != nil {
		return storage.ErrChanged
	}
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel()
	copier := store.client.Bucket(store.bucketOf(kept.Key)).Object(kept.Key).CopierFrom(store.client.Bucket(store.bucket).Object(stored.Key).Generation(generation))
	copier.ContentType, copier.ContentDisposition = kept.Type, kept.Disposition
	if _, err = copier.Run(ctx); isMissing(err) {
		return store.refusal(ctx, stored, err)
	}
	return err
}

func (store Storage) refusal(ctx context.Context, stored storage.Stored, refused error) error {
	current, err := store.read(ctx, stored.Key)
	if errors.Is(err, storage.ErrNotUploaded) || err == nil && current.Version != stored.Version {
		return errors.Join(storage.ErrChanged, refused)
	}
	return errors.Join(refused, err)
}

func (store Storage) Download(_ context.Context, key string, lifetime time.Duration) (string, error) {
	if err := storage.CheckKey(key); err != nil {
		return "", err
	}
	return store.sign(store.bucketOf(key), key, &gcs.SignedURLOptions{Method: http.MethodGet, Expires: time.Now().Add(lifetime)})
}

func (store Storage) Delete(ctx context.Context, key string) error {
	if err := storage.CheckKey(key); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if size, err := storage.UploadSize(key); err == nil && size > partSize {
		uploads, err := store.unfinished(ctx, key)
		if err != nil {
			return err
		}
		for _, upload := range uploads {
			if err := store.abort(ctx, upload); err != nil {
				return err
			}
		}
	}
	return store.remove(ctx, key)
}

func (store Storage) Clean(ctx context.Context, before time.Time) (int, error) {
	count := 0
	objects := store.client.Bucket(store.bucket).Objects(ctx, &gcs.Query{Prefix: uploadFolder})
	for {
		found, err := objects.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return count, err
		}
		if !found.Created.Before(before) {
			continue
		}
		if err := store.remove(ctx, found.Name); err != nil {
			return count, err
		}
		count++
	}
	uploads, err := store.unfinished(ctx, uploadFolder)
	if err != nil {
		return count, err
	}
	for _, upload := range uploads {
		if !upload.Started.Before(before) {
			continue
		}
		if err := store.abort(ctx, upload); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (store Storage) read(ctx context.Context, key string) (storage.Stored, error) {
	found, err := store.client.Bucket(store.bucket).Object(key).ReadCompressed(true).NewRangeReader(ctx, 0, storage.StartLength)
	if isMissing(err) {
		return storage.Stored{}, storage.ErrNotUploaded
	}
	if err != nil {
		return storage.Stored{}, err
	}
	start, err := io.ReadAll(io.LimitReader(found, storage.StartLength))
	if err = errors.Join(err, found.Close()); err != nil {
		return storage.Stored{}, err
	}
	return storage.Stored{
		Key: key, Type: found.Attrs.ContentType, Size: found.Attrs.Size, Version: strconv.FormatInt(found.Attrs.Generation, 10), Start: start,
	}, nil
}

func (store Storage) remove(ctx context.Context, key string) error {
	if err := store.client.Bucket(store.bucketOf(key)).Object(key).Delete(ctx); err != nil && !isMissing(err) {
		return err
	}
	return nil
}

func (store Storage) sign(bucket, key string, options *gcs.SignedURLOptions) (string, error) {
	options.Scheme, options.Insecure = gcs.SigningSchemeV4, strings.HasPrefix(store.endpoint, "http://")
	return store.client.Bucket(bucket).SignedURL(key, options)
}

func (store Storage) bucketOf(key string) string {
	if storage.IsPublic(key) {
		return store.publicBucket
	}
	return store.bucket
}

func lengthOf(size int64) []string {
	return []string{"content-length:" + strconv.FormatInt(size, 10)}
}

func isMissing(err error) bool {
	var answer *googleapi.Error
	return errors.Is(err, gcs.ErrObjectNotExist) || errors.As(err, &answer) && (answer.Code == http.StatusNotFound || answer.Code == http.StatusPreconditionFailed)
}
