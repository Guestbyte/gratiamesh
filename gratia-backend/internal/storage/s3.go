package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type s3Store struct {
	cfg    Config
	client *s3.Client
}

var ErrObjectTooLarge = errors.New("storage: object exceeds size limit")

func readLimitedObject(body io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 || maxBytes == int64(^uint64(0)>>1) {
		return nil, fmt.Errorf("storage: invalid object size limit")
	}
	data, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrObjectTooLarge
	}
	return data, nil
}

// NewS3Store creates an S3-compatible client (SeaweedFS / MinIO).
func NewS3Store(cfg Config) (Store, error) {
	return newS3Store(cfg, nil)
}

func newS3Store(cfg Config, httpClient awsconfig.HTTPClient) (Store, error) {
	endpoint := strings.TrimRight(cfg.Endpoint, "/")
	resolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, _ ...interface{}) (aws.Endpoint, error) {
		if service == s3.ServiceID {
			return aws.Endpoint{URL: endpoint, HostnameImmutable: true}, nil
		}
		return aws.Endpoint{}, fmt.Errorf("unknown service %s", service)
	})
	loadOptions := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")),
		awsconfig.WithEndpointResolverWithOptions(resolver),
	}
	if httpClient != nil {
		loadOptions = append(loadOptions, awsconfig.WithHTTPClient(httpClient))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), loadOptions...)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = cfg.ForcePathStyle
	})
	return &s3Store{cfg: cfg, client: client}, nil
}

func (s *s3Store) Enabled() bool { return true }

func (s *s3Store) EnsureBucket(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.cfg.Bucket)})
	if err == nil {
		return nil
	}
	_, err = s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(s.cfg.Bucket)})
	return err
}

// Ping checks that the configured bucket is reachable (HeadBucket only).
func (s *s3Store) Ping(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.cfg.Bucket)})
	return err
}

func (s *s3Store) Put(ctx context.Context, objectKey, contentType string, body []byte) error {
	objectKey = strings.TrimPrefix(objectKey, "/")
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.cfg.Bucket),
		Key:         aws.String(objectKey),
		Body:        bytes.NewReader(body),
		ContentType: aws.String(contentType),
	})
	return err
}

func (s *s3Store) Get(ctx context.Context, objectKey string) ([]byte, string, error) {
	return s.GetLimited(ctx, objectKey, 100<<20)
}

// GetLimited retrieves at most maxBytes, detecting overflow after reading only
// maxBytes+1 so callers can enforce endpoint-specific artifact limits.
func (s *s3Store) GetLimited(ctx context.Context, objectKey string, maxBytes int64) ([]byte, string, error) {
	objectKey = strings.TrimPrefix(objectKey, "/")
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.cfg.Bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return nil, "", err
	}
	defer out.Body.Close()
	if out.ContentLength != nil && *out.ContentLength > maxBytes {
		return nil, "", ErrObjectTooLarge
	}
	data, err := readLimitedObject(out.Body, maxBytes)
	if err != nil {
		return nil, "", err
	}
	ct := ""
	if out.ContentType != nil {
		ct = *out.ContentType
	}
	return data, ct, nil
}

func (s *s3Store) Delete(ctx context.Context, objectKey string) error {
	objectKey = strings.TrimPrefix(objectKey, "/")
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.cfg.Bucket),
		Key:    aws.String(objectKey),
	})
	return err
}

// DeletePrefix removes all objects under a prefix (best-effort).
func DeletePrefix(ctx context.Context, store Store, prefix string) error {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return nil
	}
	prefix = strings.TrimPrefix(prefix, "/")
	var token *string
	for {
		out, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(s.cfg.Bucket),
			Prefix:            aws.String(prefix),
			ContinuationToken: token,
		})
		if err != nil {
			return err
		}
		if len(out.Contents) == 0 {
			return nil
		}
		objs := make([]types.ObjectIdentifier, 0, len(out.Contents))
		for _, o := range out.Contents {
			if o.Key != nil {
				objs = append(objs, types.ObjectIdentifier{Key: o.Key})
			}
		}
		_, err = s.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(s.cfg.Bucket),
			Delete: &types.Delete{Objects: objs},
		})
		if err != nil {
			return err
		}
		if !aws.ToBool(out.IsTruncated) {
			return nil
		}
		token = out.NextContinuationToken
	}
}
