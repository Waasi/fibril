package datatest

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

func Decimal(text string) data.Decimal {
	parsed, err := data.ParseDecimal(text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func File(name, mediaType string) data.File {
	return data.File{Key: sampleKey, Name: name, Size: 1024, Type: mediaType, UploadedAt: time.Date(2024, time.February, 29, 12, 30, 0, 0, time.UTC)}
}

func Same(t testing.TB, got, want any) {
	t.Helper()
	gotJSON, gotErr := json.MarshalIndent(got, "", "  ")
	wantJSON, wantErr := json.MarshalIndent(want, "", "  ")
	if gotErr != nil || wantErr != nil {
		t.Fatalf("got %v, want %v: %v, %v", got, want, gotErr, wantErr)
	}
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("got %s\nwant %s", gotJSON, wantJSON)
	}
}
