package s3

import "time"

const (
	bucketSetting       = "STORAGE_BUCKET"
	publicBucketSetting = "STORAGE_PUBLIC_BUCKET"
	endpointSetting     = "STORAGE_ENDPOINT"
	regionSetting       = "STORAGE_REGION"
	keyIDSetting        = "STORAGE_ACCESS_KEY_ID"
	secretSetting       = "STORAGE_SECRET_ACCESS_KEY"

	uploadFolder = "uploads/"
	partSize     = 16 << 20
	callTimeout  = 30 * time.Second
	copyTimeout  = 15 * time.Minute
)
