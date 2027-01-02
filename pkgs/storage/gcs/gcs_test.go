package gcs_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/gcs"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

func configure(t *testing.T, settings map[string]string) *google {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	fake, endpoint := newGoogle(t, &key.PublicKey)
	credentials, err := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "test", "private_key_id": "1", "client_email": "app@test.iam.gserviceaccount.com", "client_id": "1",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})), "token_uri": endpoint + "/token",
	})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(file, credentials, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"GOOGLE_APPLICATION_CREDENTIALS": file, "STORAGE_EMULATOR_HOST": "", "STORAGE_BUCKET": "media", "STORAGE_PUBLIC_BUCKET": "", "STORAGE_ENDPOINT": endpoint,
	} {
		t.Setenv(name, value)
	}
	for name, value := range settings {
		t.Setenv(name, value)
	}
	return fake
}

func open(t *testing.T) gcs.Storage {
	t.Helper()
	store, err := gcs.New(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestGCSBehavesLikeAnyStorage(t *testing.T) {
	storagetest.Run(t, func(t *testing.T) (storage.Storage, *http.Client) {
		configure(t, map[string]string{"STORAGE_PUBLIC_BUCKET": "open-media"})
		return open(t), &http.Client{Timeout: time.Minute}
	})
}

func TestSettingsThatAreMissingOrWrongAreNamed(t *testing.T) {
	for name, value := range map[string]string{"STORAGE_BUCKET": "", "STORAGE_ENDPOINT": "storage.googleapis.com", "GOOGLE_APPLICATION_CREDENTIALS": "/nowhere.json"} {
		configure(t, map[string]string{name: value})
		if _, err := gcs.New(t.Context()); !errors.Is(err, gcs.ErrNotConfigured) || !strings.Contains(err.Error(), name) && !strings.Contains(err.Error(), "/nowhere.json") {
			t.Errorf("%s=%s: %v", name, value, err)
		}
	}
}

func TestCredentialsThatCannotSignAreRefusedAtTheStart(t *testing.T) {
	configure(t, nil)
	file := filepath.Join(t.TempDir(), "person.json")
	if err := os.WriteFile(file, []byte(`{"type": "authorized_user", "client_id": "a", "client_secret": "b", "refresh_token": "c"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", file)
	t.Setenv("GCE_METADATA_HOST", "127.0.0.1:1")
	if _, err := gcs.New(t.Context()); !errors.Is(err, gcs.ErrNotConfigured) || !strings.Contains(err.Error(), "can't sign links") {
		t.Error(err)
	}
}

func TestLinksAreForOneSizeAndType(t *testing.T) {
	configure(t, map[string]string{"STORAGE_ENDPOINT": ""})
	link, err := open(t).Upload(t.Context(), storage.Upload{Key: storage.NewUploadKey(5), Type: "image/png", Lifetime: 10 * time.Minute})
	if err != nil || len(link.Parts) != 1 {
		t.Fatalf("%+v, %v", link, err)
	}
	address, err := url.Parse(link.Parts[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	if address.Scheme != "https" || address.Host != "storage.googleapis.com" || address.Path != "/media/"+link.Key {
		t.Errorf("the link is %s", address)
	}
	if signed := address.Query().Get("X-Goog-SignedHeaders"); signed != "content-length;content-type;host" {
		t.Errorf("the signature covers %s", signed)
	}
}

func TestPublicFilesGoToThePublicBucket(t *testing.T) {
	configure(t, map[string]string{"STORAGE_ENDPOINT": "", "STORAGE_PUBLIC_BUCKET": "open-media"})
	store := open(t)
	for isPublic, bucket := range map[bool]string{true: "open-media", false: "media"} {
		key := storage.NewKey(isPublic)
		address, err := store.Download(t.Context(), key, time.Hour)
		if err != nil || !strings.HasPrefix(address, "https://storage.googleapis.com/"+bucket+"/"+key+"?") {
			t.Errorf("%s: %s, %v", key, address, err)
		}
	}
}

func TestFailuresOfGoogleAreNotMissingFiles(t *testing.T) {
	fake := configure(t, nil)
	fake.failure = http.StatusForbidden
	store := open(t)
	for _, size := range []int64{5, 100 << 20} {
		key := storage.NewUploadKey(size)
		_, checkErr := store.Check(t.Context(), key)
		_, cleanErr := store.Clean(t.Context(), time.Now())
		for name, err := range map[string]error{
			"check": checkErr, "clean": cleanErr, "delete": store.Delete(t.Context(), key),
			"keep": store.Keep(t.Context(), storage.Stored{Key: key, Version: "1"}, storage.Kept{Key: storage.NewKey(false)}),
		} {
			if err == nil || errors.Is(err, storage.ErrNotUploaded) || errors.Is(err, storage.ErrChanged) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestAMissingPublicBucketIsNotAChangedUpload(t *testing.T) {
	fake := configure(t, map[string]string{"STORAGE_PUBLIC_BUCKET": "nowhere"})
	fake.missingBucket = "nowhere"
	store := open(t)
	link, err := store.Upload(t.Context(), storage.Upload{Key: storage.NewUploadKey(5), Type: "text/plain", Lifetime: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if err := storagetest.Send(t.Context(), http.DefaultClient, link, []byte("first")); err != nil {
		t.Fatal(err)
	}
	stored, err := store.Check(t.Context(), link.Key)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Keep(t.Context(), stored, storage.Kept{Key: storage.NewKey(true)}); err == nil || errors.Is(err, storage.ErrChanged) {
		t.Errorf("the public bucket is missing: %v", err)
	}
	stored.Version = "99"
	if err := store.Keep(t.Context(), stored, storage.Kept{Key: storage.NewKey(false)}); !errors.Is(err, storage.ErrChanged) {
		t.Errorf("the upload changed: %v", err)
	}
}
