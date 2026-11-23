package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"
)

const (
	defaultBucketListLimit = 50
	maxBucketListLimit     = 200
	defaultStatsMaxObjects = 10000
)

func init() {
	register("storage.list_buckets", actionListBuckets)
	register("storage.list_objects", actionListBucketObjects)
	register("storage.bucket_stats", actionBucketStats)
}

func actionListBuckets(ctx context.Context, _ *db.Queries, _ json.RawMessage) (string, error) {
	store := storage.Default()
	if !store.Enabled() {
		return "", fmt.Errorf("object storage disabled")
	}
	buckets, err := storage.ListBuckets(ctx, store)
	if err != nil {
		return "", err
	}
	cfg := storage.ConfigFromEnv()
	items := make([]map[string]interface{}, 0, len(buckets))
	for _, b := range buckets {
		item := map[string]interface{}{"name": b.Name}
		if b.Name == cfg.Bucket {
			item["default"] = true
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{
		"endpoint":      cfg.Endpoint,
		"defaultBucket": cfg.Bucket,
		"count":         len(items),
		"buckets":       items,
	})
}

func actionListBucketObjects(ctx context.Context, _ *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Bucket            string `json:"bucket"`
		Prefix            string `json:"prefix"`
		Limit             int    `json:"limit"`
		ContinuationToken string `json:"continuation_token"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	store := storage.Default()
	if !store.Enabled() {
		return "", fmt.Errorf("object storage disabled")
	}
	limit := params.Limit
	if limit <= 0 {
		limit = defaultBucketListLimit
	}
	if limit > maxBucketListLimit {
		limit = maxBucketListLimit
	}
	cfg := storage.ConfigFromEnv()
	bucket := strings.TrimSpace(params.Bucket)
	if bucket == "" {
		bucket = cfg.Bucket
	}
	prefix := strings.TrimSpace(params.Prefix)
	objs, next, err := storage.ListObjectsPage(ctx, store, bucket, prefix, strings.TrimSpace(params.ContinuationToken), int32(limit))
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(objs))
	var pageBytes int64
	for _, o := range objs {
		pageBytes += o.Size
		items = append(items, map[string]interface{}{
			"key":       o.Key,
			"size":      o.Size,
			"sizeHuman": storage.FormatBytes(o.Size),
		})
	}
	out := map[string]interface{}{
		"bucket":         bucket,
		"prefix":         prefix,
		"count":          len(items),
		"pageBytes":      pageBytes,
		"pageBytesHuman": storage.FormatBytes(pageBytes),
		"truncated":      next != "",
		"objects":        items,
	}
	if next != "" {
		out["continuationToken"] = next
	}
	return encodeJSON(out)
}

func actionBucketStats(ctx context.Context, _ *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Bucket     string `json:"bucket"`
		Prefix     string `json:"prefix"`
		MaxObjects int    `json:"max_objects"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	store := storage.Default()
	if !store.Enabled() {
		return "", fmt.Errorf("object storage disabled")
	}
	cfg := storage.ConfigFromEnv()
	bucket := strings.TrimSpace(params.Bucket)
	if bucket == "" {
		bucket = cfg.Bucket
	}
	maxObjects := params.MaxObjects
	if maxObjects <= 0 {
		maxObjects = defaultStatsMaxObjects
	}
	stats, err := storage.PrefixStats(ctx, store, bucket, params.Prefix, maxObjects)
	if err != nil {
		return "", err
	}
	largest := make([]map[string]interface{}, 0, len(stats.Largest))
	for _, o := range stats.Largest {
		largest = append(largest, map[string]interface{}{
			"key": o.Key, "size": o.Size, "sizeHuman": storage.FormatBytes(o.Size),
		})
	}
	top := make([]map[string]interface{}, 0, len(stats.TopPrefixes))
	for _, p := range stats.TopPrefixes {
		top = append(top, map[string]interface{}{
			"prefix": p.Prefix, "objectCount": p.ObjectCount,
			"totalBytes": p.TotalBytes, "totalHuman": storage.FormatBytes(p.TotalBytes),
		})
	}
	return encodeJSON(map[string]interface{}{
		"bucket":         stats.Bucket,
		"prefix":         stats.Prefix,
		"objectCount":    stats.ObjectCount,
		"totalBytes":     stats.TotalBytes,
		"totalHuman":     storage.FormatBytes(stats.TotalBytes),
		"truncated":      stats.Truncated,
		"scannedMax":     stats.ScannedMax,
		"largestObjects": largest,
		"topPrefixes":    top,
	})
}
