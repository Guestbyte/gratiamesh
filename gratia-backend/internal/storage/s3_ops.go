package storage

import (
	"context"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// GetObject reads an object from the given bucket (empty bucket uses store default).
func GetObject(ctx context.Context, store Store, bucket, objectKey string) ([]byte, string, error) {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return nil, "", ErrDisabled
	}
	b := resolveBucket(s, bucket)
	objectKey = strings.TrimPrefix(objectKey, "/")
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(b),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return nil, "", err
	}
	defer out.Body.Close()
	data, err := io.ReadAll(io.LimitReader(out.Body, 100<<20))
	if err != nil {
		return nil, "", err
	}
	ct := ""
	if out.ContentType != nil {
		ct = *out.ContentType
	}
	return data, ct, nil
}

// ListAllPrefix lists objects under prefix with full pagination. maxObjects 0 = no limit.
func ListAllPrefix(ctx context.Context, store Store, bucket, prefix string, maxObjects int) ([]ObjectMeta, error) {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return nil, ErrDisabled
	}
	b := resolveBucket(s, bucket)
	prefix = strings.TrimPrefix(strings.TrimSpace(prefix), "/")
	var out []ObjectMeta
	var token *string
	for {
		maxKeys := int32(1000)
		if maxObjects > 0 && len(out) >= maxObjects {
			break
		}
		if maxObjects > 0 {
			remaining := maxObjects - len(out)
			if remaining < 1000 {
				maxKeys = int32(remaining)
			}
		}
		in := &s3.ListObjectsV2Input{
			Bucket:            aws.String(b),
			Prefix:            aws.String(prefix),
			MaxKeys:           aws.Int32(maxKeys),
			ContinuationToken: token,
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
			if maxObjects > 0 && len(out) >= maxObjects {
				break
			}
		}
		if !aws.ToBool(res.IsTruncated) || res.NextContinuationToken == nil {
			break
		}
		token = res.NextContinuationToken
	}
	return out, nil
}

// ListPrefixSample lists up to sampleMax keys for probe UI.
func ListPrefixSample(ctx context.Context, store Store, bucket, prefix string, sampleMax int32) ([]ObjectMeta, bool, error) {
	if sampleMax <= 0 {
		sampleMax = 20
	}
	objs, err := ListPrefix(ctx, store, bucket, prefix, sampleMax+1)
	if err != nil {
		return nil, false, err
	}
	truncated := len(objs) > int(sampleMax)
	if truncated {
		objs = objs[:sampleMax]
	}
	return objs, truncated, nil
}

func resolveBucket(s *s3Store, bucket string) string {
	b := strings.TrimSpace(bucket)
	if b == "" {
		return s.cfg.Bucket
	}
	return b
}

// ListObjectsPage lists one page of objects; continuationToken empty on first call.
func ListObjectsPage(
	ctx context.Context,
	store Store,
	bucket, prefix, continuationToken string,
	maxKeys int32,
) ([]ObjectMeta, string, error) {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return nil, "", ErrDisabled
	}
	if maxKeys <= 0 {
		maxKeys = 1000
	}
	b := resolveBucket(s, bucket)
	prefix = strings.TrimPrefix(strings.TrimSpace(prefix), "/")
	var token *string
	if continuationToken != "" {
		token = aws.String(continuationToken)
	}
	in := &s3.ListObjectsV2Input{
		Bucket:            aws.String(b),
		Prefix:            aws.String(prefix),
		MaxKeys:           aws.Int32(maxKeys),
		ContinuationToken: token,
	}
	res, err := s.client.ListObjectsV2(ctx, in)
	if err != nil {
		return nil, "", err
	}
	var out []ObjectMeta
	for _, o := range res.Contents {
		if o.Key == nil {
			continue
		}
		key := *o.Key
		if strings.HasSuffix(key, "/") {
			continue
		}
		out = append(out, ObjectMeta{Key: key, Size: aws.ToInt64(o.Size)})
	}
	next := ""
	if aws.ToBool(res.IsTruncated) && res.NextContinuationToken != nil {
		next = *res.NextContinuationToken
	}
	return out, next, nil
}
