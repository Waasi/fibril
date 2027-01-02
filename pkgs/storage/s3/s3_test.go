package s3_test

import (
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/s3"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

const (
	serverVariable   = "FIBRIL_TEST_S3_ENDPOINT"
	requiredVariable = "FIBRIL_TEST_S3_REQUIRED"
	testKey          = "fibril"
	testSecret       = "fibril-secret"
)

func configure(t *testing.T, settings map[string]string) {
	t.Helper()
	for _, name := range os.Environ() {
		name, _, _ = strings.Cut(name, "=")
		if strings.HasPrefix(name, "AWS_") || strings.HasPrefix(name, "STORAGE_") {
			t.Setenv(name, "")
		}
	}
	t.Setenv("AWS_CONFIG_FILE", "/nowhere")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nowhere")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	for name, value := range settings {
		t.Setenv(name, value)
	}
}

func settingsFor(endpoint string) map[string]string {
	return map[string]string{
		"STORAGE_BUCKET": "media", "STORAGE_ENDPOINT": endpoint, "STORAGE_REGION": "us-east-1",
		"STORAGE_ACCESS_KEY_ID": testKey, "STORAGE_SECRET_ACCESS_KEY": testSecret,
	}
}

func open(t *testing.T, settings map[string]string) s3.Storage {
	t.Helper()
	configure(t, settings)
	store, err := s3.New(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestSettingsThatAreMissingOrWrongAreNamed(t *testing.T) {
	for name, change := range map[string]map[string]string{
		"STORAGE_BUCKET":            {"STORAGE_BUCKET": ""},
		"STORAGE_ENDPOINT":          {"STORAGE_ENDPOINT": "s3.example.com"},
		"STORAGE_REGION":            {"STORAGE_REGION": ""},
		"STORAGE_ACCESS_KEY_ID":     {"STORAGE_ACCESS_KEY_ID": ""},
		"STORAGE_SECRET_ACCESS_KEY": {"STORAGE_SECRET_ACCESS_KEY": ""},
	} {
		configure(t, settingsFor("https://s3.example.com"))
		for setting, value := range change {
			t.Setenv(setting, value)
		}
		if _, err := s3.New(t.Context()); !errors.Is(err, s3.ErrNotConfigured) || !strings.Contains(err.Error(), name) {
			t.Errorf("%v: %v", change, err)
		}
	}
}

func TestAWSNeedsNoSettingsOfItsOwn(t *testing.T) {
	store := open(t, map[string]string{"STORAGE_BUCKET": "media", "AWS_REGION": "eu-west-1", "AWS_ACCESS_KEY_ID": "AKIDTEST", "AWS_SECRET_ACCESS_KEY": "secret"})
	address, err := store.Download(t.Context(), storage.NewKey(false), time.Hour)
	if err != nil || !strings.HasPrefix(address, "https://media.s3.eu-west-1.amazonaws.com/files/") || !strings.Contains(address, "AKIDTEST") || !strings.Contains(address, "X-Amz-Expires=3600") {
		t.Errorf("%s, %v", address, err)
	}
}

func TestLinksAreForOneSizeAndType(t *testing.T) {
	store := open(t, settingsFor("https://s3.example.com"))
	link, err := store.Upload(t.Context(), storage.Upload{Key: storage.NewUploadKey(5), Type: "image/png", Lifetime: 10 * time.Minute})
	if err != nil || len(link.Parts) != 1 {
		t.Fatalf("%+v, %v", link, err)
	}
	address, err := url.Parse(link.Parts[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	if address.Host != "s3.example.com" || address.Path != "/media/"+link.Key || address.Query().Get("X-Amz-Expires") != "600" {
		t.Errorf("the link is %s", address)
	}
	if signed := strings.Split(address.Query().Get("X-Amz-SignedHeaders"), ";"); !slices.Equal(signed, []string{"content-length", "content-type", "host"}) {
		t.Errorf("the signature covers %v", signed)
	}
	if strings.Contains(strings.ToLower(address.RawQuery), "checksum") {
		t.Errorf("the link asks for a checksum that browsers don't send: %s", address)
	}
}

func TestPublicFilesGoToThePublicBucket(t *testing.T) {
	settings := settingsFor("https://s3.example.com")
	settings["STORAGE_PUBLIC_BUCKET"] = "open-media"
	store := open(t, settings)
	for isPublic, bucket := range map[bool]string{true: "open-media", false: "media"} {
		key := storage.NewKey(isPublic)
		address, err := store.Download(t.Context(), key, time.Hour)
		if err != nil || !strings.HasPrefix(address, "https://s3.example.com/"+bucket+"/"+key+"?") {
			t.Errorf("%s: %s, %v", key, address, err)
		}
	}
}

func TestFailuresOfTheProviderAreNotMissingFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
	}))
	t.Cleanup(server.Close)
	store := open(t, settingsFor(server.URL))
	key := storage.NewUploadKey(5)
	_, checkErr := store.Check(t.Context(), key)
	_, cleanErr := store.Clean(t.Context(), time.Now())
	for name, err := range map[string]error{
		"check": checkErr, "clean": cleanErr, "delete": store.Delete(t.Context(), key),
		"keep": store.Keep(t.Context(), storage.Stored{Key: key}, storage.Kept{Key: storage.NewKey(false)}),
	} {
		if err == nil || errors.Is(err, storage.ErrNotUploaded) || errors.Is(err, storage.ErrChanged) || !strings.Contains(err.Error(), "AccessDenied") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOnlyUploadsThatChangedHaveToBeSentAgain(t *testing.T) {
	for name, test := range map[string]struct {
		source    int
		version   string
		refusal   int
		isChanged bool
	}{
		"public bucket missing": {http.StatusPartialContent, "1", http.StatusNotFound, false},
		"upload missing":        {http.StatusNotFound, "1", http.StatusNotFound, true},
		"upload changed":        {http.StatusPartialContent, "2", http.StatusPreconditionFailed, true},
		"upload unreadable":     {http.StatusForbidden, "1", http.StatusNotFound, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodPut {
					http.Error(writer, "<Error><Code>Refused</Code></Error>", test.refusal)
					return
				}
				writer.Header().Set("ETag", test.version)
				writer.Header().Set("Content-Range", "bytes 0-4/5")
				writer.WriteHeader(test.source)
			}))
			t.Cleanup(server.Close)
			settings := settingsFor(server.URL)
			settings["STORAGE_PUBLIC_BUCKET"] = "nowhere"
			err := open(t, settings).Keep(t.Context(), storage.Stored{Key: storage.NewUploadKey(5), Version: "1"}, storage.Kept{Key: storage.NewKey(true)})
			if err == nil || errors.Is(err, storage.ErrChanged) != test.isChanged || !strings.Contains(err.Error(), "Refused") {
				t.Error(err)
			}
		})
	}
}

func TestS3BehavesLikeAnyStorage(t *testing.T) {
	endpoint := os.Getenv(serverVariable)
	if endpoint == "" {
		if os.Getenv(requiredVariable) != "" {
			t.Fatal(serverVariable + " has to be set")
		}
		t.Skip(serverVariable + " is not set")
	}
	storagetest.Run(t, func(t *testing.T) (storage.Storage, *http.Client) {
		settings := settingsFor(endpoint)
		settings["STORAGE_BUCKET"], settings["STORAGE_PUBLIC_BUCKET"] = createBucket(t, endpoint), createBucket(t, endpoint)
		return open(t, settings), &http.Client{Timeout: time.Minute}
	})
}

func createBucket(t *testing.T, endpoint string) string {
	t.Helper()
	client := awss3.New(awss3.Options{
		BaseEndpoint: &endpoint, Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(testKey, testSecret, ""),
	})
	name := "fibril-" + strings.ToLower(rand.Text())
	if _, err := client.CreateBucket(t.Context(), &awss3.CreateBucketInput{Bucket: aws.String(name)}); err != nil {
		t.Fatal(err)
	}
	return name
}
