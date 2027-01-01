package s3

import "github.com/aws/aws-sdk-go-v2/service/s3"

type Storage struct {
	client       *s3.Client
	signer       *s3.PresignClient
	bucket       string
	publicBucket string
}
