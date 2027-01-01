package gcs

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"
	"google.golang.org/api/transport/http"
)

func New(ctx context.Context) (Storage, error) {
	bucket, endpoint := os.Getenv(bucketSetting), strings.TrimSuffix(os.Getenv(endpointSetting), "/")
	if bucket == "" {
		return Storage{}, fmt.Errorf("%w: set %s to the name of your bucket", ErrNotConfigured, bucketSetting)
	}
	options := []option.ClientOption{option.WithScopes(storage.ScopeReadWrite)}
	if endpoint != "" {
		if parsed, err := url.Parse(endpoint); err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
			return Storage{}, fmt.Errorf("%w: %s is %q, use an address such as %s, or leave it out", ErrNotConfigured, endpointSetting, endpoint, standardEndpoint)
		}
		options = append(options, option.WithEndpoint(endpoint+"/storage/v1/"))
	}
	caller, _, err := http.NewClient(ctx, options...)
	if err != nil {
		return Storage{}, fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	client, err := storage.NewClient(ctx, options...)
	if err != nil {
		return Storage{}, fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	store := Storage{
		client: client, caller: caller, endpoint: cmp.Or(endpoint, standardEndpoint),
		bucket: bucket, publicBucket: cmp.Or(os.Getenv(publicBucketSetting), bucket),
	}
	if _, err := store.Download(ctx, sampleKey, callTimeout); err != nil {
		return Storage{}, fmt.Errorf("%w: these credentials can't sign links. Use the key file of a service account, or a service account with the role Service Account Token Creator on itself: %w", ErrNotConfigured, err)
	}
	return store, nil
}
