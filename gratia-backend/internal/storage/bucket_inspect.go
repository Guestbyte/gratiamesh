package storage

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// BucketInfo is a bucket visible to the configured S3 credentials.
type BucketInfo struct {
	Name string
}

// ListBuckets lists buckets on the configured endpoint (SeaweedFS / MinIO / S3).
func ListBuckets(ctx context.Context, store Store) ([]BucketInfo, error) {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return nil, ErrDisabled
	}
	out, err := s.client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return nil, err
	}
	items := make([]BucketInfo, 0, len(out.Buckets))
	for _, b := range out.Buckets {
		if b.Name == nil || strings.TrimSpace(*b.Name) == "" {
			continue
		}
		items = append(items, BucketInfo{Name: *b.Name})
	}
	return items, nil
}

// PrefixStatsResult summarizes objects under a bucket prefix.
type PrefixStatsResult struct {
	Bucket       string
	Prefix       string
	ObjectCount  int64
	TotalBytes   int64
	Truncated    bool
	ScannedMax   int
	Largest      []ObjectMeta // up to a few heaviest keys seen
	TopPrefixes  []PrefixCount
}

// PrefixCount aggregates bytes/count by first path segment under the scan prefix.
type PrefixCount struct {
	Prefix      string
	ObjectCount int64
	TotalBytes  int64
}

// PrefixStats walks objects under prefix (paginated) up to maxObjects and sums sizes.
// maxObjects <= 0 defaults to 10_000. Largest keeps the top 10 by size.
func PrefixStats(ctx context.Context, store Store, bucket, prefix string, maxObjects int) (PrefixStatsResult, error) {
	s, ok := store.(*s3Store)
	if !ok || !s.Enabled() {
		return PrefixStatsResult{}, ErrDisabled
	}
	if maxObjects <= 0 {
		maxObjects = 10_000
	}
	if maxObjects > 100_000 {
		maxObjects = 100_000
	}
	b := resolveBucket(s, bucket)
	prefix = strings.TrimPrefix(strings.TrimSpace(prefix), "/")
	res := PrefixStatsResult{
		Bucket:     b,
		Prefix:     prefix,
		ScannedMax: maxObjects,
	}
	segCounts := map[string]*PrefixCount{}
	var token *string
	for {
		maxKeys := int32(1000)
		remaining := maxObjects - int(res.ObjectCount)
		if remaining <= 0 {
			res.Truncated = true
			break
		}
		if remaining < 1000 {
			maxKeys = int32(remaining)
		}
		page, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(b),
			Prefix:            aws.String(prefix),
			MaxKeys:           aws.Int32(maxKeys),
			ContinuationToken: token,
		})
		if err != nil {
			return PrefixStatsResult{}, err
		}
		for _, o := range page.Contents {
			if o.Key == nil {
				continue
			}
			key := *o.Key
			if strings.HasSuffix(key, "/") {
				continue
			}
			size := aws.ToInt64(o.Size)
			res.ObjectCount++
			res.TotalBytes += size
			res.Largest = insertLargest(res.Largest, ObjectMeta{Key: key, Size: size}, 10)
			seg := firstSegment(prefix, key)
			if seg != "" {
				pc, ok := segCounts[seg]
				if !ok {
					pc = &PrefixCount{Prefix: seg}
					segCounts[seg] = pc
				}
				pc.ObjectCount++
				pc.TotalBytes += size
			}
			if int(res.ObjectCount) >= maxObjects {
				res.Truncated = true
				break
			}
		}
		if res.Truncated || !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			if aws.ToBool(page.IsTruncated) && int(res.ObjectCount) >= maxObjects {
				res.Truncated = true
			}
			break
		}
		token = page.NextContinuationToken
	}
	for _, pc := range segCounts {
		res.TopPrefixes = append(res.TopPrefixes, *pc)
	}
	sortPrefixCounts(res.TopPrefixes)
	if len(res.TopPrefixes) > 20 {
		res.TopPrefixes = res.TopPrefixes[:20]
	}
	return res, nil
}

func firstSegment(scanPrefix, key string) string {
	rest := key
	if scanPrefix != "" {
		rest = strings.TrimPrefix(key, scanPrefix)
		rest = strings.TrimPrefix(rest, "/")
	}
	if rest == "" {
		return ""
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[:i]
	}
	return "(root)"
}

func insertLargest(cur []ObjectMeta, o ObjectMeta, keep int) []ObjectMeta {
	cur = append(cur, o)
	for i := len(cur) - 1; i > 0; i-- {
		if cur[i].Size <= cur[i-1].Size {
			break
		}
		cur[i], cur[i-1] = cur[i-1], cur[i]
	}
	if len(cur) > keep {
		cur = cur[:keep]
	}
	return cur
}

func sortPrefixCounts(items []PrefixCount) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].TotalBytes > items[i].TotalBytes {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

// FormatBytes returns a human-readable size (binary units).
func FormatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	v := float64(n)
	for _, u := range units {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, u)
		}
	}
	return fmt.Sprintf("%.1f PiB", v/1024)
}
