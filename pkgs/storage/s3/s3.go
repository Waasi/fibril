package s3

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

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
		signed, err := store.signer.PresignPutObject(ctx, &s3.PutObjectInput{
			Bucket: &store.bucket, Key: &upload.Key, ContentType: &upload.Type, ContentLength: &size,
		}, s3.WithPresignExpires(upload.Lifetime))
		if err != nil {
			return storage.Link{}, err
		}
		link.Parts[0].Method, link.Parts[0].URL = signed.Method, signed.URL
		link.Parts[0].Headers = map[string]string{"Content-Type": upload.Type}
		return link, nil
	}
	started, err := store.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: &store.bucket, Key: &upload.Key, ContentType: &upload.Type,
	})
	if err != nil {
		return storage.Link{}, err
	}
	for index, part := range link.Parts {
		signed, err := store.signer.PresignUploadPart(ctx, &s3.UploadPartInput{
			Bucket: &store.bucket, Key: &upload.Key, UploadId: started.UploadId, PartNumber: aws.Int32(int32(index + 1)), ContentLength: &part.Size,
		}, s3.WithPresignExpires(upload.Lifetime))
		if err != nil {
			return storage.Link{}, err
		}
		link.Parts[index].Method, link.Parts[index].URL = signed.Method, signed.URL
	}
	return link, nil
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
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel()
	_, err := store.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket: store.bucketOf(kept.Key), Key: &kept.Key, CopySource: aws.String(url.PathEscape(store.bucket) + "/" + stored.Key),
		CopySourceIfMatch: &stored.Version, MetadataDirective: types.MetadataDirectiveReplace,
		ContentType: &kept.Type, ContentDisposition: &kept.Disposition,
	})
	if status := statusOf(err); status == http.StatusNotFound || status == http.StatusPreconditionFailed {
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

func (store Storage) Download(ctx context.Context, key string, lifetime time.Duration) (string, error) {
	if err := storage.CheckKey(key); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	signed, err := store.signer.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: store.bucketOf(key), Key: &key}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return "", err
	}
	return signed.URL, nil
}

func (store Storage) Delete(ctx context.Context, key string) error {
	if err := storage.CheckKey(key); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if size, err := storage.UploadSize(key); err == nil && size > partSize {
		if err := store.abort(ctx, key); err != nil {
			return err
		}
	}
	return store.remove(ctx, key)
}

func (store Storage) Clean(ctx context.Context, before time.Time) (int, error) {
	count := 0
	pages := s3.NewListObjectsV2Paginator(store.client, &s3.ListObjectsV2Input{Bucket: &store.bucket, Prefix: aws.String(uploadFolder)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return count, err
		}
		for _, found := range page.Contents {
			if !aws.ToTime(found.LastModified).Before(before) {
				continue
			}
			if err := store.remove(ctx, aws.ToString(found.Key)); err != nil {
				return count, err
			}
			count++
		}
	}
	unfinished, err := store.unfinished(ctx, uploadFolder)
	if err != nil {
		return count, err
	}
	for _, upload := range unfinished {
		if !aws.ToTime(upload.Initiated).Before(before) {
			continue
		}
		if err := store.discard(ctx, upload); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (store Storage) read(ctx context.Context, key string) (storage.Stored, error) {
	found, err := store.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &store.bucket, Key: &key, Range: aws.String("bytes=0-" + strconv.Itoa(storage.StartLength-1)),
	})
	if statusOf(err) == http.StatusNotFound {
		return storage.Stored{}, storage.ErrNotUploaded
	}
	if err != nil {
		return storage.Stored{}, err
	}
	start, err := io.ReadAll(io.LimitReader(found.Body, storage.StartLength))
	if err = errors.Join(err, found.Body.Close()); err != nil {
		return storage.Stored{}, err
	}
	return storage.Stored{
		Key: key, Type: aws.ToString(found.ContentType), Size: totalSize(found), Version: aws.ToString(found.ETag), Start: start,
	}, nil
}

func (store Storage) complete(ctx context.Context, key string, size int64) error {
	uploads, err := store.unfinished(ctx, key)
	if err != nil {
		return err
	}
	if len(uploads) == 0 {
		return nil
	}
	wanted := storage.Parts(size, partSize)
	var sent []types.CompletedPart
	pages := s3.NewListPartsPaginator(store.client, &s3.ListPartsInput{Bucket: &store.bucket, Key: &key, UploadId: uploads[0].UploadId})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if statusOf(err) == http.StatusNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		for _, part := range page.Parts {
			if len(sent) >= len(wanted) || int(aws.ToInt32(part.PartNumber)) != len(sent)+1 || aws.ToInt64(part.Size) != wanted[len(sent)].Size {
				return storage.ErrNotUploaded
			}
			sent = append(sent, types.CompletedPart{PartNumber: part.PartNumber, ETag: part.ETag})
		}
	}
	if len(sent) != len(wanted) {
		return storage.ErrNotUploaded
	}
	_, err = store.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: &store.bucket, Key: &key, UploadId: uploads[0].UploadId, MultipartUpload: &types.CompletedMultipartUpload{Parts: sent},
	})
	if statusOf(err) == http.StatusNotFound {
		return nil
	}
	return err
}

func (store Storage) unfinished(ctx context.Context, prefix string) ([]types.MultipartUpload, error) {
	var uploads []types.MultipartUpload
	pages := s3.NewListMultipartUploadsPaginator(store.client, &s3.ListMultipartUploadsInput{Bucket: &store.bucket, Prefix: &prefix})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, upload := range page.Uploads {
			if strings.HasPrefix(aws.ToString(upload.Key), prefix) {
				uploads = append(uploads, upload)
			}
		}
	}
	return uploads, nil
}

func (store Storage) abort(ctx context.Context, key string) error {
	uploads, err := store.unfinished(ctx, key)
	if err != nil {
		return err
	}
	for _, upload := range uploads {
		if err := store.discard(ctx, upload); err != nil {
			return err
		}
	}
	return nil
}

func (store Storage) discard(ctx context.Context, upload types.MultipartUpload) error {
	_, err := store.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: &store.bucket, Key: upload.Key, UploadId: upload.UploadId})
	if statusOf(err) == http.StatusNotFound {
		return nil
	}
	return err
}

func (store Storage) remove(ctx context.Context, key string) error {
	_, err := store.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: store.bucketOf(key), Key: &key})
	if statusOf(err) == http.StatusNotFound {
		return nil
	}
	return err
}

func (store Storage) bucketOf(key string) *string {
	if storage.IsPublic(key) {
		return &store.publicBucket
	}
	return &store.bucket
}

func totalSize(found *s3.GetObjectOutput) int64 {
	_, total, _ := strings.Cut(aws.ToString(found.ContentRange), "/")
	if size, err := strconv.ParseInt(total, 10, 64); err == nil {
		return size
	}
	return aws.ToInt64(found.ContentLength)
}

func statusOf(err error) int {
	var response *awshttp.ResponseError
	if errors.As(err, &response) {
		return response.HTTPStatusCode()
	}
	return 0
}
