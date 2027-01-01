package gcs

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/waasi/fibril/pkgs/storage"
)

func (store Storage) start(ctx context.Context, key, mediaType string) (string, error) {
	var started startedUpload
	err := store.call(ctx, http.MethodPost, "/"+key, url.Values{"uploads": {""}}, mediaType, nil, &started)
	if err == nil && started.ID == "" {
		return "", errors.New("google cloud storage started an upload without an ID")
	}
	return started.ID, err
}

func (store Storage) complete(ctx context.Context, key string, size int64) error {
	uploads, err := store.unfinished(ctx, key)
	if err != nil || len(uploads) == 0 {
		return err
	}
	id := url.Values{"uploadId": {uploads[0].ID}}
	var sent sentParts
	if err := store.call(ctx, http.MethodGet, "/"+key, id, "", nil, &sent); err != nil {
		return ignoreMissing(err)
	}
	wanted := storage.Parts(size, partSize)
	if len(sent.Parts) != len(wanted) {
		return storage.ErrNotUploaded
	}
	finished := completion{}
	for index, part := range sent.Parts {
		if part.Number != index+1 || part.Size != wanted[index].Size {
			return storage.ErrNotUploaded
		}
		finished.Parts = append(finished.Parts, sentPart{Number: part.Number, ETag: part.ETag})
	}
	body, err := xml.Marshal(finished)
	if err != nil {
		return err
	}
	return ignoreMissing(store.call(ctx, http.MethodPost, "/"+key, id, "application/xml", body, nil))
}

func (store Storage) unfinished(ctx context.Context, prefix string) ([]unfinishedUpload, error) {
	var uploads []unfinishedUpload
	query := url.Values{"uploads": {""}, "prefix": {prefix}}
	for {
		var page unfinishedUploads
		if err := store.call(ctx, http.MethodGet, "", query, "", nil, &page); err != nil {
			return nil, err
		}
		uploads = append(uploads, page.Uploads...)
		if !page.IsTruncated || page.NextKey == "" {
			return uploads, nil
		}
		query.Set("key-marker", page.NextKey)
		query.Set("upload-id-marker", page.NextID)
	}
}

func (store Storage) abort(ctx context.Context, upload unfinishedUpload) error {
	return ignoreMissing(store.call(ctx, http.MethodDelete, "/"+upload.Key, url.Values{"uploadId": {upload.ID}}, "", nil, nil))
}

func (store Storage) call(ctx context.Context, method, path string, query url.Values, mediaType string, body []byte, answer any) error {
	request, err := http.NewRequestWithContext(ctx, method, store.endpoint+"/"+url.PathEscape(store.bucket)+path+"?"+query.Encode(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	if mediaType != "" {
		request.Header.Set("Content-Type", mediaType)
	}
	response, err := store.caller.Do(request)
	if err != nil {
		return err
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, largestAnswer))
	if err = errors.Join(err, response.Body.Close()); err != nil {
		return err
	}
	if response.StatusCode == http.StatusNotFound && path != "" {
		return fmt.Errorf("%w: %.200s", errMissing, content)
	}
	if response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("google cloud storage answered %d: %.500s", response.StatusCode, content)
	}
	if answer == nil {
		return nil
	}
	return xml.Unmarshal(content, answer)
}

func ignoreMissing(err error) error {
	if errors.Is(err, errMissing) {
		return nil
	}
	return err
}
