package storage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gratia/internal/ssrf"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// InlineS3Config is the JSON shape for external_inline knowledge / datasource S3.
type InlineS3Config struct {
	AWSAccessKeyID     string `json:"aws_access_key_id"`
	AWSSecretAccessKey string `json:"aws_secret_access_key"`
	AWSRegion          string `json:"aws_region"`
	BucketName         string `json:"bucket_name"`
	EndpointURL        string `json:"endpoint_url"`
	PathPrefix         string `json:"path_prefix"`
	ForcePathStyle     *bool  `json:"force_path_style"`
}

// inlineS3HTTPClient pins public DNS results and blocks private targets for
// user-configured S3-compatible endpoints.
func inlineS3HTTPClient() *http.Client {
	return ssrf.SafeHTTPClient(30 * time.Second)
}

// StoreFromInlineConfig builds an S3-compatible store from inline credentials (AWS, MinIO, etc.).
func StoreFromInlineConfig(cfg InlineS3Config) (Store, error) {
	region := strings.TrimSpace(cfg.AWSRegion)
	if region == "" {
		region = "us-east-1"
	}
	forcePath := true
	if cfg.ForcePathStyle != nil {
		forcePath = *cfg.ForcePathStyle
	}
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.EndpointURL), "/")
	if endpoint != "" {
		if err := ssrf.AssertSafeHTTPURL(endpoint); err != nil {
			return nil, fmt.Errorf("unsafe endpoint_url: %w", err)
		}
		return newS3Store(Config{
			Enabled:        true,
			Endpoint:       endpoint,
			AccessKey:      strings.TrimSpace(cfg.AWSAccessKeyID),
			SecretKey:      strings.TrimSpace(cfg.AWSSecretAccessKey),
			Region:         region,
			Bucket:         strings.TrimSpace(cfg.BucketName),
			ForcePathStyle: forcePath,
		}, inlineS3HTTPClient())
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion(region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			strings.TrimSpace(cfg.AWSAccessKeyID),
			strings.TrimSpace(cfg.AWSSecretAccessKey),
			"",
		)),
	)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(awsCfg)
	return &s3Store{
		cfg: Config{
			Enabled:        true,
			Region:         region,
			Bucket:         strings.TrimSpace(cfg.BucketName),
			AccessKey:      cfg.AWSAccessKeyID,
			SecretKey:      cfg.AWSSecretAccessKey,
			ForcePathStyle: false,
		},
		client: client,
	}, nil
}
