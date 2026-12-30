package files

import (
	"reflect"
	"regexp"

	"github.com/waasi/fibril/pkgs/models"
)

var (
	fileType  = reflect.TypeFor[models.StoredFile]()
	rowNumber = regexp.MustCompile(`\[[^\]]*\]`)
	sizeText  = regexp.MustCompile(`^([1-9][0-9]{0,6})(KB|MB|GB)$`)

	units = map[string]int64{"KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30}

	kinds = map[string]rule{
		"image": {maximum: 10 << 20, types: []string{"image/jpeg", "image/png", "image/webp", "image/gif", "image/avif"}},
		"audio": {maximum: 200 << 20, types: []string{"audio/mpeg", "audio/mp4", "audio/aac", "audio/wav", "audio/ogg", "audio/flac", "audio/webm"}},
		"video": {maximum: 2 << 30, types: []string{"video/mp4", "video/webm", "video/quicktime"}},
		"file": {maximum: 50 << 20, isDownload: true, types: []string{
			"application/pdf", docx, xlsx, pptx, "application/msword", "application/vnd.ms-excel", "application/vnd.ms-powerpoint",
			odt, ods, odp, "text/plain", "text/csv", "text/markdown", "application/zip",
		}},
	}

	endings = map[string][]string{
		"image/jpeg": {".jpg", ".jpeg"}, "audio/mp4": {".m4a", ".mp4"}, "audio/ogg": {".ogg", ".oga"}, "audio/webm": {".webm"},
		"video/quicktime": {".mov"}, "text/markdown": {".md", ".markdown"}, "text/plain": {".txt"}, "video/mp4": {".mp4", ".m4v"},
	}

	aliases = map[string]string{
		"image/jpg": "image/jpeg", "image/pjpeg": "image/jpeg", "image/x-png": "image/png",
		"audio/mp3": "audio/mpeg", "audio/x-mpeg": "audio/mpeg", "audio/x-mp3": "audio/mpeg",
		"audio/x-m4a": "audio/mp4", "audio/m4a": "audio/mp4", "audio/x-aac": "audio/aac", "audio/aacp": "audio/aac",
		"audio/x-wav": "audio/wav", "audio/wave": "audio/wav", "audio/vnd.wave": "audio/wav", "audio/x-flac": "audio/flac",
		"video/x-m4v": "video/mp4", "video/x-quicktime": "video/quicktime", "text/x-markdown": "text/markdown",
		"application/x-zip-compressed": "application/zip", "application/x-zip": "application/zip", "application/x-pdf": "application/pdf",
	}

	looksLike = map[string][]string{
		"image/png":                     {"image/apng"},
		"audio/mp4":                     {"video/mp4", "audio/x-m4a"},
		"video/mp4":                     {"audio/mp4", "video/quicktime", "video/x-m4v"},
		"video/quicktime":               {"video/mp4"},
		"audio/webm":                    {"video/webm"},
		"audio/ogg":                     {"application/ogg", "video/ogg"},
		"text/plain":                    {"text/csv", "text/tab-separated-values", "application/json"},
		"text/csv":                      {"text/plain", "text/tab-separated-values"},
		"text/markdown":                 {"text/plain", "text/csv"},
		docx:                            {"application/zip"},
		xlsx:                            {"application/zip"},
		pptx:                            {"application/zip"},
		"application/msword":            {"application/x-ole-storage"},
		"application/vnd.ms-excel":      {"application/x-ole-storage"},
		"application/vnd.ms-powerpoint": {"application/x-ole-storage"},
	}
)
