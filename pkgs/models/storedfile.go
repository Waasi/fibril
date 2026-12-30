package models

import "encoding/json"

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
