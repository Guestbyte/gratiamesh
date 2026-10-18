package storage

import (
	"context"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// ObjectMeta describes an object in the configured bucket.
type ObjectMeta struct {
	Key         string
	Size        int64
	ContentType string
}

// ListPrefix lists object keys under prefix (maxKeys 0 = 1000).
func ListPrefix(ctx context.Context, store Store, bucket, prefix string, maxKeys int32) ([]ObjectMeta, error) {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return nil, ErrDisabled
	}
	if maxKeys <= 0 {
		maxKeys = 1000
	}
	b := strings.TrimSpace(bucket)
	if b == "" {
		b = s.cfg.Bucket
	}
	prefix = strings.TrimPrefix(strings.TrimSpace(prefix), "/")
	var token *string
	var out []ObjectMeta
	for {
		in := &s3.ListObjectsV2Input{
			Bucket:  aws.String(b),
			Prefix:  aws.String(prefix),
			MaxKeys: aws.Int32(maxKeys - int32(len(out))),
		}
		if token != nil {
			in.ContinuationToken = token
		}
		res, err := s.client.ListObjectsV2(ctx, in)
		if err != nil {
			return nil, err
		}
		for _, o := range res.Contents {
			if o.Key == nil {
				continue
			}
			key := *o.Key
			if strings.HasSuffix(key, "/") {
				continue
			}
			out = append(out, ObjectMeta{
				Key:  key,
				Size: aws.ToInt64(o.Size),
			})
		}
		if !aws.ToBool(res.IsTruncated) || len(out) >= int(maxKeys) {
			break
		}
		token = res.NextContinuationToken
	}
	if len(out) > int(maxKeys) {
		out = out[:maxKeys]
	}
	return out, nil
}
