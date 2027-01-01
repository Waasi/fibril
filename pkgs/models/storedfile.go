package models

import (
	"encoding/json"
	"fmt"
)

func (file StoredFile) IsZero() bool {
	return file.Key == ""
}

func (file StoredFile) MarshalJSON() ([]byte, error) {
	if file.IsZero() {
		return []byte("null"), nil
	}
	type plain StoredFile
	return json.Marshal(plain(file))
}

func (file StoredFile) SizeText() string {
	size, unit := float64(file.Size), "bytes"
	for _, larger := range []string{"KB", "MB", "GB"} {
		if size < 1024 {
			break
		}
		size, unit = size/1024, larger
	}
	if unit == "bytes" || size >= 10 {
		return fmt.Sprintf("%.0f %s", size, unit)
	}
	return fmt.Sprintf("%.1f %s", size, unit)
}
