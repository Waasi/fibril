package storage

func Parts(total, size int64) []Part {
	var parts []Part
	for offset := int64(0); offset < total; offset += size {
		parts = append(parts, Part{Headers: map[string]string{}, Offset: offset, Size: min(size, total-offset)})
	}
	return parts
}
