package storage

import (
	"os"
	"strconv"
	"strings"
)

// Config holds S3-compatible object storage settings (SeaweedFS, MinIO, etc.).
type Config struct {
	Enabled        bool
	Endpoint       string
	AccessKey      string
	SecretKey      string
	Region         string
	Bucket         string
	ForcePathStyle bool
}

func ConfigFromEnv() Config {
	endpoint := strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	enabled := endpoint != ""
	if v := strings.TrimSpace(os.Getenv("S3_ENABLED")); v != "" {
		enabled, _ = strconv.ParseBool(v)
	}
	bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	if bucket == "" {
		bucket = "gratia"
	}
	region := strings.TrimSpace(os.Getenv("S3_REGION"))
	if region == "" {
		region = "us-east-1"
	}
	forcePath := true
	if v := strings.TrimSpace(os.Getenv("S3_FORCE_PATH_STYLE")); v != "" {
		forcePath, _ = strconv.ParseBool(v)
	}
	return Config{
		Enabled:        enabled,
		Endpoint:       endpoint,
		AccessKey:      strings.TrimSpace(os.Getenv("S3_ACCESS_KEY")),
		SecretKey:      strings.TrimSpace(os.Getenv("S3_SECRET_KEY")),
		Region:         region,
		Bucket:         bucket,
		ForcePathStyle: forcePath,
	}
}
