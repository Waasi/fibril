package storage_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/memory"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

func TestSettingsHaveDefaults(t *testing.T) {
	settings, err := storage.ReadSettings()
	want := storage.Settings{UploadLifetime: 15 * time.Minute, ViewLifetime: 6 * time.Hour, CleanAfter: 24 * time.Hour}
	if err != nil || settings != want {
		t.Errorf("got %+v, %v", settings, err)
	}
}

func TestSettingsCanBeChanged(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_LIFETIME", "5m")
	t.Setenv("STORAGE_VIEW_LIFETIME", "1h")
	t.Setenv("STORAGE_CLEAN_AFTER", "48h")
	t.Setenv("STORAGE_PUBLIC_URL", "https://media.example.com/shop/")
	settings, err := storage.ReadSettings()
	want := storage.Settings{UploadLifetime: 5 * time.Minute, ViewLifetime: time.Hour, CleanAfter: 48 * time.Hour, PublicURL: "https://media.example.com/shop"}
	if err != nil || settings != want {
		t.Errorf("got %+v, %v", settings, err)
	}
}

func TestInvalidSettingsNameTheSetting(t *testing.T) {
	for _, test := range [][2]string{
		{"STORAGE_UPLOAD_LIFETIME", "15"}, {"STORAGE_UPLOAD_LIFETIME", "10s"}, {"STORAGE_VIEW_LIFETIME", "-1h"}, {"STORAGE_VIEW_LIFETIME", "169h"},
		{"STORAGE_CLEAN_AFTER", "1h"}, {"STORAGE_PUBLIC_URL", "media.example.com"}, {"STORAGE_PUBLIC_URL", "ftp://media.example.com"}, {"STORAGE_PUBLIC_URL", "https://a.example/?b=c"},
	} {
		t.Run(test[0]+"="+test[1], func(t *testing.T) {
			t.Setenv(test[0], test[1])
			if _, err := storage.ReadSettings(); !errors.Is(err, storage.ErrSetting) || !strings.Contains(err.Error(), test[0]) {
				t.Errorf("got %v", err)
			}
		})
	}
}

func TestLinksForLargeFilesLiveLonger(t *testing.T) {
	settings, err := storage.ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	for size, want := range map[int64]time.Duration{1: 15 * time.Minute, 450_000_000: 15 * time.Minute, 2_000_000_000: 4000 * time.Second} {
		if got := settings.UploadLifetimeOf(size); got != want {
			t.Errorf("%d bytes: %v, want %v", size, got, want)
		}
	}
}

func request(t *testing.T, store storage.Storage, method, path string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, "https://shop.example"+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := storagetest.Client(storage.NewLinks(store)).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return response
}

func TestPublicFilesHaveAPermanentLink(t *testing.T) {
	key := storage.NewKey(true)
	for _, method := range []string{"GET", "HEAD"} {
		response := request(t, memory.New(), method, "/storage/"+key)
		if location := response.Header.Get("Location"); response.StatusCode != http.StatusFound || !strings.HasPrefix(location, "https://storage.test/"+key+"?signature=") {
			t.Errorf("%s: %d to %q", method, response.StatusCode, location)
		}
		if control := response.Header.Get("Cache-Control"); control != "public, max-age=300" {
			t.Errorf("%s: cached as %q", method, control)
		}
	}
	t.Setenv("STORAGE_PUBLIC_URL", "https://media.example.com")
	response := request(t, memory.New(), "GET", "/storage/"+key)
	if location := response.Header.Get("Location"); location != "https://media.example.com/"+key {
		t.Errorf("with an address of its own: %q", location)
	}
}

func TestPrivateFilesHaveNoPermanentLink(t *testing.T) {
	store := memory.New()
	for _, key := range []string{storage.NewKey(false), storage.NewUploadKey(5), "public/short", "public/../" + storage.NewKey(false)} {
		for _, suffix := range []string{"", "?signature=x"} {
			if response := request(t, store, "GET", "/storage/"+key+suffix); response.StatusCode != http.StatusNotFound {
				t.Errorf("%s: %d", key+suffix, response.StatusCode)
			}
		}
	}
	if response := request(t, store, "DELETE", "/storage/"+storage.NewKey(true)); response.StatusCode != http.StatusNotFound {
		t.Errorf("deleting a public file: %d", response.StatusCode)
	}
	if response := request(t, nil, "GET", "/storage/"+storage.NewKey(true)); response.StatusCode != http.StatusNotFound {
		t.Errorf("without storage: %d", response.StatusCode)
	}
}

func TestWrongSettingsStopTheApp(t *testing.T) {
	t.Setenv("STORAGE_VIEW_LIFETIME", "soon")
	defer func() {
		if recover() == nil {
			t.Error("the app starts")
		}
	}()
	storage.NewLinks(memory.New())
}

func TestCleaningRunsOnlyWhenAsked(t *testing.T) {
	for name, test := range map[string]struct {
		arguments  []string
		isCleaning bool
	}{"no arguments": {nil, false}, "another argument": {[]string{"serve", "storage:clean"}, false}, "cleaning": {[]string{"storage:clean"}, true}} {
		store := memory.New()
		if _, err := store.Upload(t.Context(), storage.Upload{Key: storage.NewUploadKey(5), Type: "text/plain", Lifetime: time.Minute}); err != nil {
			t.Fatal(err)
		}
		if isCleaning, err := storage.CleanUp(t.Context(), store, test.arguments); err != nil || isCleaning != test.isCleaning {
			t.Errorf("%s: %v, %v", name, isCleaning, err)
		}
	}
}

func TestCleaningRemovesOnlyOldUploads(t *testing.T) {
	for setting, before := range map[string]time.Duration{"": 24 * time.Hour, "48h": 48 * time.Hour} {
		t.Setenv("STORAGE_CLEAN_AFTER", setting)
		cleaner := &cleaner{Storage: memory.New()}
		if _, err := storage.CleanUp(t.Context(), cleaner, []string{"storage:clean"}); err != nil {
			t.Fatal(err)
		}
		if age := time.Since(cleaner.before); age < before || age > before+time.Minute {
			t.Errorf("%q removes uploads older than %s", setting, age)
		}
	}
	t.Setenv("STORAGE_CLEAN_AFTER", "soon")
	for _, arguments := range [][]string{{"storage:clean"}, nil} {
		if _, err := storage.CleanUp(t.Context(), memory.New(), arguments); !errors.Is(err, storage.ErrSetting) {
			t.Errorf("%v accepts a wrong setting: %v", arguments, err)
		}
	}
}

type cleaner struct {
	*memory.Storage
	before time.Time
}

func (cleaner *cleaner) Clean(_ context.Context, before time.Time) (int, error) {
	cleaner.before = before
	return 0, nil
}
