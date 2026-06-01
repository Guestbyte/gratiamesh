package knowledgesvc

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

// S3ProbeSample is returned by connection probe endpoints.
type S3ProbeSample struct {
	Bucket            string   `json:"bucket"`
	Prefix            string   `json:"prefix"`
	ObjectCountSample int      `json:"object_count_sample"`
	Truncated         bool     `json:"truncated"`
	ObjectKeys        []string `json:"object_keys"`
}

// S3ProbeResult is the probe API response.
type S3ProbeResult struct {
	OK      bool           `json:"ok"`
	Message string         `json:"message,omitempty"`
	Sample  *S3ProbeSample `json:"sample,omitempty"`
}

// ProbeS3Connection tests list access and returns a sample of object keys.
func ProbeS3Connection(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	platformBucket, prefix string,
) (*S3ProbeResult, error) {
	conn, err := ResolveS3ConnectionFromProbeInput(ctx, q, mode, datasourceID, inlineJSON, platformBucket, prefix)
	if err != nil {
		return &S3ProbeResult{OK: false, Message: err.Error()}, nil
	}
	if conn.Bucket == "" {
		return &S3ProbeResult{OK: false, Message: "bucket_name required"}, nil
	}
	objs, truncated, err := storage.ListPrefixSample(ctx, conn.Store, conn.Bucket, conn.Prefix, 20)
	if err != nil {
		return &S3ProbeResult{OK: false, Message: err.Error()}, nil
	}
	keys := make([]string, 0, len(objs))
	for _, o := range objs {
		if isSyncableKey(o.Key) {
			keys = append(keys, o.Key)
		}
	}
	msg := "connected"
	if len(keys) == 0 && !truncated {
		msg = "connected (no indexable objects under prefix yet)"
	}
	return &S3ProbeResult{
		OK:      true,
		Message: msg,
		Sample: &S3ProbeSample{
			Bucket:            conn.Bucket,
			Prefix:            conn.Prefix,
			ObjectCountSample: len(keys),
			Truncated:         truncated,
			ObjectKeys:        keys,
		},
	}, nil
}

// ValidateInlineS3ForProbe ensures minimum fields for probe/create.
func ValidateInlineS3ForProbe(cfg storage.InlineS3Config) error {
	if strings.TrimSpace(cfg.BucketName) == "" {
		return fmt.Errorf("bucket_name required")
	}
	if strings.TrimSpace(cfg.AWSAccessKeyID) == "" || strings.TrimSpace(cfg.AWSSecretAccessKey) == "" {
		return fmt.Errorf("aws credentials required")
	}
	return nil
}
