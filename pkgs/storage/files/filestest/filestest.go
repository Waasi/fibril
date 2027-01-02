package filestest

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/files"
	"github.com/waasi/fibril/pkgs/storage/files/internal/walk"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

func Sample[T any](t testing.TB, field string) (files.Request, []byte) {
	t.Helper()
	accepted := files.Accepts[T](field).Types
	for mediaType := range strings.SplitSeq(accepted, ",") {
		if _, isKnown := samples[mediaType]; isKnown {
			return SampleOf(t, field, mediaType)
		}
	}
	t.Fatalf("there is no sample file for %s, which accepts %q: upload your own file in this test, with filestest.Send", field, accepted)
	return files.Request{}, nil
}

func SampleOf(t testing.TB, field, mediaType string) (files.Request, []byte) {
	t.Helper()
	known, isKnown := samples[mediaType]
	if !isKnown {
		t.Fatalf("there is no sample file of the type %s", mediaType)
	}
	return files.Request{Field: field, Name: "sample" + known.ending, Type: mediaType, Size: int64(len(known.content))}, []byte(known.content)
}

func Send(t testing.TB, store storage.Storage, link storage.Link, content []byte) {
	t.Helper()
	if err := storagetest.Send(t.Context(), clientOf(store), link, content); err != nil {
		t.Fatal(err)
	}
}

func Upload[T any](t testing.TB, store storage.Storage, document T) T {
	t.Helper()
	recordFiles := files.New[T](store)
	return walk.Map(document, func(at walk.Place, file models.StoredFile) models.StoredFile {
		request, content := Sample[T](t, at.Path)
		if _, isKnown := samples[file.Type]; isKnown && slices.Contains(strings.Split(files.Accepts[T](at.Path).Types, ","), file.Type) {
			request, content = SampleOf(t, at.Path, file.Type)
			request.Name = cmp.Or(file.Name, request.Name)
		}
		link, err := recordFiles.Link(t.Context(), request)
		if err != nil {
			t.Fatal(err)
		}
		Send(t, store, link, content)
		return models.StoredFile{Key: link.Key, Name: request.Name}
	})
}

func Save[T any](t testing.TB, store storage.Storage, records files.Store[T], document T) T {
	t.Helper()
	saved, err := files.New[T](store).Create(t.Context(), records, Upload(t, store, document))
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func ExpectStored[T any](t testing.TB, store storage.Storage, document T) {
	t.Helper()
	expectAnswers(t, store, document, http.StatusOK)
}

func ExpectGone[T any](t testing.TB, store storage.Storage, document T) {
	t.Helper()
	expectAnswers(t, store, document, http.StatusNotFound)
}

func WithoutLinks[T any](document T) T {
	return walk.Map(document, func(_ walk.Place, file models.StoredFile) models.StoredFile {
		file.URL = ""
		return file
	})
}

func expectAnswers[T any](t testing.TB, store storage.Storage, document T, want int) {
	t.Helper()
	count := 0
	walk.Map(document, func(at walk.Place, file models.StoredFile) models.StoredFile {
		count++
		address, err := store.Download(t.Context(), file.Key, linkLifetime)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := clientOf(store).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != want {
			t.Errorf("%s: storage answered %d for %s, want %d", at.Path, response.StatusCode, file.Key, want)
		}
		return file
	})
	if count == 0 {
		t.Error("the record has no files: add one to the sample that this test uses")
	}
}

func clientOf(store storage.Storage) *http.Client {
	switch known := store.(type) {
	case interface{ Client() *http.Client }:
		return known.Client()
	case storage.Server:
		return storagetest.Client(storage.NewLinks(store))
	}
	return http.DefaultClient
}
