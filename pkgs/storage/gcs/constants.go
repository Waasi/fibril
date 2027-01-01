package gcs

import "time"

const (
	bucketSetting       = "STORAGE_BUCKET"
	publicBucketSetting = "STORAGE_PUBLIC_BUCKET"
	endpointSetting     = "STORAGE_ENDPOINT"

	standardEndpoint = "https://storage.googleapis.com"
	uploadFolder     = "uploads/"
	sampleKey        = "files/SAMPLEFILESAMPLEFILESAMPLE"
	partSize         = 32 << 20
	signingAtOnce    = 16
	largestAnswer    = 4 << 20
	callTimeout      = 30 * time.Second
	copyTimeout      = 15 * time.Minute
)
