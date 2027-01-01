package models

import "testing"

func TestSizesAreEasyToRead(t *testing.T) {
	for size, want := range map[int64]string{
		0: "0 bytes", 1023: "1023 bytes", 1024: "1.0 KB", 1536: "1.5 KB", 10 << 20: "10 MB", 2 << 30: "2.0 GB", 5000 << 30: "5000 GB",
	} {
		if got := (StoredFile{Size: size}).SizeText(); got != want {
			t.Errorf("%d: %q, want %q", size, got, want)
		}
	}
}
