package storage

import "time"

const (
	Path          = "/storage/"
	CleanArgument = "storage:clean"
	MaximumSize   = 5 << 30
	StartLength   = 4096
	publicFolder  = "public/"
	privateFolder = "files/"
	uploadFolder  = "uploads/"

	uploadLifetimeSetting = "STORAGE_UPLOAD_LIFETIME"
	viewLifetimeSetting   = "STORAGE_VIEW_LIFETIME"
	cleanAfterSetting     = "STORAGE_CLEAN_AFTER"
	publicURLSetting      = "STORAGE_PUBLIC_URL"

	shortestLifetime     = time.Minute
	longestLifetime      = 7 * 24 * time.Hour
	slowestUpload        = 500_000
	publicRedirectMaxAge = 5 * time.Minute
	signatureParameter   = "signature"
)
