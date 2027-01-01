package storagetest

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/storage"
)

func Run(t *testing.T, open Open) {
	for name, check := range map[string]func(t *testing.T, store storage.Storage, client *http.Client){
		"files are uploaded, kept and downloaded":    checkRoundTrip,
		"large files are uploaded in parts":          checkLargeFile,
		"links allow only their size and type":       checkLinks,
		"unfinished uploads are not files":           checkUnfinished,
		"a file changed after its check is not kept": checkSwapped,
		"deleting twice is no error":                 checkDelete,
		"old uploads are cleaned":                    checkClean,
		"other keys are refused":                     checkKeys,
	} {
		t.Run(name, func(t *testing.T) {
			store, client := open(t)
			check(t, store, client)
		})
	}
}

func uploadLink(t *testing.T, store storage.Storage, mediaType string, size int) storage.Link {
	t.Helper()
	upload := storage.Upload{Key: storage.NewUploadKey(int64(size)), Type: mediaType, Lifetime: lifetime}
	link, err := store.Upload(t.Context(), upload)
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(link.ExpiresAt); link.Key != upload.Key || left <= 0 || left > lifetime {
		t.Errorf("link: %+v", link)
	}
	var next int64
	for _, part := range link.Parts {
		if part.Offset != next || part.Size < 1 {
			t.Fatalf("part at %d of %d bytes, want it at %d", part.Offset, part.Size, next)
		}
		if part.Method == "" || part.URL == "" || part.Headers == nil {
			t.Errorf("part at %d has the method %q, the link %q and the headers %v", part.Offset, part.Method, part.URL, part.Headers)
		}
		next += part.Size
	}
	if next != int64(size) {
		t.Fatalf("the parts have %d bytes, want %d", next, size)
	}
	return link
}

func uploaded(t *testing.T, store storage.Storage, client *http.Client, mediaType string, content []byte) storage.Stored {
	t.Helper()
	link := uploadLink(t, store, mediaType, len(content))
	if err := Send(t.Context(), client, link, content); err != nil {
		t.Fatal(err)
	}
	stored, err := store.Check(t.Context(), link.Key)
	if err != nil {
		t.Fatal(err)
	}
	start := content[:min(len(content), storage.StartLength)]
	if stored.Key != link.Key || stored.Type != mediaType || stored.Size != int64(len(content)) || !bytes.Equal(stored.Start, start) {
		t.Errorf("stored %s of type %s with %d bytes, starting with %d", stored.Key, stored.Type, stored.Size, len(stored.Start))
	}
	return stored
}

func download(t *testing.T, store storage.Storage, client *http.Client, key, byteRange string) (*http.Response, []byte) {
	t.Helper()
	address, err := store.Download(t.Context(), key, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if byteRange != "" {
		request.Header.Set("Range", byteRange)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(response.Body)
	if err = errors.Join(err, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	return response, content
}

func checkRoundTrip(t *testing.T, store storage.Storage, client *http.Client) {
	content := []byte("some text to keep")
	stored := uploaded(t, store, client, "text/csv", content)
	kept := storage.Kept{Key: storage.NewKey(false), Type: "text/plain", Disposition: `attachment; filename="notes.txt"`}
	if err := store.Keep(t.Context(), stored, kept); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(t.Context(), stored.Key); err != nil {
		t.Fatal(err)
	}
	response, received := download(t, store, client, kept.Key, "")
	if response.StatusCode != http.StatusOK || !bytes.Equal(received, content) {
		t.Errorf("downloaded %d %q", response.StatusCode, received)
	}
	if mediaType := response.Header.Get("Content-Type"); !strings.HasPrefix(mediaType, kept.Type) {
		t.Errorf("the type is %q", mediaType)
	}
	if disposition := response.Header.Get("Content-Disposition"); disposition != kept.Disposition {
		t.Errorf("the disposition is %q", disposition)
	}
	response, received = download(t, store, client, kept.Key, "bytes=5-8")
	if response.StatusCode != http.StatusPartialContent || string(received) != "text" {
		t.Errorf("a range: %d %q", response.StatusCode, received)
	}
	if response, _ = download(t, store, client, stored.Key, ""); response.StatusCode != http.StatusNotFound {
		t.Errorf("a deleted file answers %d", response.StatusCode)
	}
}

func checkLargeFile(t *testing.T, store storage.Storage, client *http.Client) {
	content := bytes.Repeat([]byte("0123456789abcdef"), largeSize/16+1)[:largeSize]
	copy(content[largeSize-3:], "end")
	link := uploadLink(t, store, "video/mp4", len(content))
	if len(link.Parts) < 2 {
		t.Fatalf("%d bytes are uploaded in %d part", len(content), len(link.Parts))
	}
	for index := len(link.Parts) - 1; index >= 0; index-- {
		part := link.Parts[index]
		if err := SendPart(t.Context(), client, part, content[part.Offset:part.Offset+part.Size]); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := store.Check(t.Context(), link.Key)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := store.Check(t.Context(), link.Key); err != nil || again.Version != stored.Version || again.Size != stored.Size {
		t.Errorf("a second check: %d bytes, %v", again.Size, err)
	}
	kept := storage.Kept{Key: storage.NewKey(true), Type: "video/mp4", Disposition: "inline"}
	if err := store.Keep(t.Context(), stored, kept); err != nil {
		t.Fatal(err)
	}
	if _, received := download(t, store, client, kept.Key, ""); !bytes.Equal(received, content) {
		t.Errorf("the %d bytes received are not the %d sent", len(received), len(content))
	}
}

func checkLinks(t *testing.T, store storage.Storage, client *http.Client) {
	link := uploadLink(t, store, "image/png", 5)
	part := link.Parts[0]
	for name, content := range map[string]string{"longer": "123456", "shorter": "1234", "empty": ""} {
		if err := SendPart(t.Context(), client, part, []byte(content)); !errors.Is(err, ErrRefused) {
			t.Errorf("a %s file: %v", name, err)
		}
	}
	changed := part
	changed.Headers = map[string]string{"Content-Type": "text/html"}
	if err := SendPart(t.Context(), client, changed, []byte("12345")); !errors.Is(err, ErrRefused) {
		t.Errorf("another type: %v", err)
	}
	changed = part
	changed.URL = strings.Replace(part.URL, link.Key, storage.NewKey(false), 1)
	if err := SendPart(t.Context(), client, changed, []byte("12345")); !errors.Is(err, ErrRefused) {
		t.Errorf("another key: %v", err)
	}
	if _, err := store.Check(t.Context(), link.Key); !errors.Is(err, storage.ErrNotUploaded) {
		t.Errorf("a refused file is in storage: %v", err)
	}
}

func checkUnfinished(t *testing.T, store storage.Storage, client *http.Client) {
	if _, err := store.Check(t.Context(), storage.NewUploadKey(5)); !errors.Is(err, storage.ErrNotUploaded) {
		t.Errorf("an unknown key: %v", err)
	}
	link := uploadLink(t, store, "video/mp4", largeSize)
	if _, err := store.Check(t.Context(), link.Key); !errors.Is(err, storage.ErrNotUploaded) {
		t.Errorf("no part: %v", err)
	}
	content := make([]byte, largeSize)
	for _, part := range link.Parts[:len(link.Parts)-1] {
		if err := SendPart(t.Context(), client, part, content[part.Offset:part.Offset+part.Size]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Check(t.Context(), link.Key); !errors.Is(err, storage.ErrNotUploaded) {
		t.Errorf("all parts but the last: %v", err)
	}
	last := link.Parts[len(link.Parts)-1]
	if err := SendPart(t.Context(), client, last, content[last.Offset:]); err != nil {
		t.Fatalf("the last part after a check: %v", err)
	}
	if stored, err := store.Check(t.Context(), link.Key); err != nil || stored.Size != largeSize {
		t.Errorf("all parts: %d bytes, %v", stored.Size, err)
	}
}

func checkSwapped(t *testing.T, store storage.Storage, client *http.Client) {
	link := uploadLink(t, store, "text/plain", 5)
	if err := Send(t.Context(), client, link, []byte("first")); err != nil {
		t.Fatal(err)
	}
	stored, err := store.Check(t.Context(), link.Key)
	if err != nil {
		t.Fatal(err)
	}
	if err := Send(t.Context(), client, link, []byte("other")); err != nil && !errors.Is(err, ErrRefused) {
		t.Fatal(err)
	}
	kept := storage.Kept{Key: storage.NewKey(false), Type: "text/plain", Disposition: "inline"}
	err = store.Keep(t.Context(), stored, kept)
	if err != nil && !errors.Is(err, storage.ErrChanged) {
		t.Fatal(err)
	}
	response, received := download(t, store, client, kept.Key, "")
	if err == nil && string(received) != "first" || err != nil && response.StatusCode != http.StatusNotFound {
		t.Errorf("kept %q, %v", received, err)
	}
}

func checkDelete(t *testing.T, store storage.Storage, client *http.Client) {
	stored := uploaded(t, store, client, "text/plain", []byte("text"))
	for range 2 {
		if err := store.Delete(t.Context(), stored.Key); err != nil {
			t.Error(err)
		}
	}
	if _, err := store.Check(t.Context(), stored.Key); !errors.Is(err, storage.ErrNotUploaded) {
		t.Errorf("a deleted file: %v", err)
	}
	unfinished := uploadLink(t, store, "video/mp4", largeSize)
	if err := store.Delete(t.Context(), unfinished.Key); err != nil {
		t.Error(err)
	}
	err := store.Keep(t.Context(), stored, storage.Kept{Key: storage.NewKey(false), Type: "text/plain", Disposition: "inline"})
	if !errors.Is(err, storage.ErrChanged) {
		t.Errorf("keeping a deleted file: %v", err)
	}
}

func checkClean(t *testing.T, store storage.Storage, client *http.Client) {
	stored := uploaded(t, store, client, "text/plain", []byte("text"))
	kept := storage.Kept{Key: storage.NewKey(false), Type: "text/plain", Disposition: "inline"}
	if err := store.Keep(t.Context(), stored, kept); err != nil {
		t.Fatal(err)
	}
	unfinished := uploadLink(t, store, "video/mp4", largeSize)
	if err := SendPart(t.Context(), client, unfinished.Parts[0], make([]byte, unfinished.Parts[0].Size)); err != nil {
		t.Fatal(err)
	}
	if count, err := store.Clean(t.Context(), time.Now().Add(-time.Hour)); err != nil || count != 0 {
		t.Errorf("removed %d uploads of the last hour, %v", count, err)
	}
	if _, err := store.Check(t.Context(), stored.Key); err != nil {
		t.Errorf("a new upload was cleaned: %v", err)
	}
	if count, err := store.Clean(t.Context(), time.Now().Add(time.Hour)); err != nil || count != 2 {
		t.Errorf("removed %d uploads, want 2, %v", count, err)
	}
	for _, key := range []string{stored.Key, unfinished.Key} {
		if _, err := store.Check(t.Context(), key); !errors.Is(err, storage.ErrNotUploaded) {
			t.Errorf("an old upload is still there: %v", err)
		}
	}
	if response, received := download(t, store, client, kept.Key, ""); response.StatusCode != http.StatusOK || string(received) != "text" {
		t.Errorf("a kept file was cleaned: %d %q", response.StatusCode, received)
	}
}

func checkKeys(t *testing.T, store storage.Storage, _ *http.Client) {
	_, err := store.Upload(t.Context(), storage.Upload{Key: storage.NewKey(false), Type: "text/plain", Lifetime: lifetime})
	if !errors.Is(err, storage.ErrInvalidKey) {
		t.Errorf("uploading to a kept file: %v", err)
	}
	for _, key := range []string{"", "uploads/", storage.NewUploadKey(0), storage.NewUploadKey(storage.MaximumSize + 1), "../secret", "uploads/../../secret", "elsewhere/" + strings.Repeat("A", 26), storage.NewUploadKey(5) + "/more"} {
		_, uploadErr := store.Upload(t.Context(), storage.Upload{Key: key, Type: "text/plain", Lifetime: lifetime})
		_, checkErr := store.Check(t.Context(), key)
		_, downloadErr := store.Download(t.Context(), key, lifetime)
		keepErr := store.Keep(t.Context(), storage.Stored{Key: storage.NewUploadKey(5)}, storage.Kept{Key: key})
		for name, err := range map[string]error{
			"upload": uploadErr, "check": checkErr, "download": downloadErr, "keep": keepErr, "delete": store.Delete(t.Context(), key),
		} {
			if !errors.Is(err, storage.ErrInvalidKey) {
				t.Errorf("%s %q: %v", name, key, err)
			}
		}
	}
}
