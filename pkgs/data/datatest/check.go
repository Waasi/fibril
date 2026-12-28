package datatest

import (
	"encoding/json"
	"testing"

	"github.com/waasi/fibril/pkgs/data"
)

func Decimal(text string) data.Decimal {
	parsed, err := data.ParseDecimal(text)
	if err != nil {
		panic(err)
	}
	return parsed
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
