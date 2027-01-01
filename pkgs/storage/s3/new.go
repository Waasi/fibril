package s3

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func New(ctx context.Context) (Storage, error) {
	bucket, endpoint := os.Getenv(bucketSetting), os.Getenv(endpointSetting)
	if bucket == "" {
		return Storage{}, fmt.Errorf("%w: set %s to the name of your bucket", ErrNotConfigured, bucketSetting)
	}
	if parsed, err := url.Parse(endpoint); endpoint != "" && (err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http") {
		return Storage{}, fmt.Errorf("%w: %s is %q, use an address such as https://s3.example.com", ErrNotConfigured, endpointSetting, endpoint)
	}
	options := []func(*config.LoadOptions) error{
		config.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
		config.WithResponseChecksumValidation(aws.ResponseChecksumValidationWhenRequired),
	}
	if region := os.Getenv(regionSetting); region != "" {
		options = append(options, config.WithRegion(region))
	}
	keyID, secret := os.Getenv(keyIDSetting), os.Getenv(secretSetting)
	if (keyID == "") != (secret == "") {
		return Storage{}, fmt.Errorf("%w: set both %s and %s, or neither to use the credentials of AWS", ErrNotConfigured, keyIDSetting, secretSetting)
	}
	if keyID != "" {
		options = append(options, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(keyID, secret, "")))
	}
	settings, err := config.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return Storage{}, fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	if settings.Region == "" {
		return Storage{}, fmt.Errorf("%w: set %s to the region of your bucket", ErrNotConfigured, regionSetting)
	}
	client := s3.NewFromConfig(settings, func(options *s3.Options) {
		if endpoint != "" {
			options.BaseEndpoint, options.UsePathStyle = aws.String(endpoint), true
		}
	})
	return Storage{
		client: client, signer: s3.NewPresignClient(client), bucket: bucket,
		publicBucket: cmp.Or(os.Getenv(publicBucketSetting), bucket),
	}, nil
}
