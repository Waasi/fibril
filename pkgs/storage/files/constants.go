package files

import "time"

const (
	tagName        = "file"
	unknownType    = "application/octet-stream"
	longestName    = 200
	cleanupTimeout = 30 * time.Second
	shownAtOnce    = 16

	docx = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	xlsx = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	pptx = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	odt  = "application/vnd.oasis.opendocument.text"
	ods  = "application/vnd.oasis.opendocument.spreadsheet"
	odp  = "application/vnd.oasis.opendocument.presentation"
)
